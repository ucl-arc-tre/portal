//go:build integration

package projects

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/ucl-arc-tre/portal/internal/controller/redcap"
	"github.com/ucl-arc-tre/portal/internal/graceful"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/web"
	"github.com/ucl-arc-tre/portal/internal/service/environments"
	"github.com/ucl-arc-tre/portal/internal/testutils/mockcontrollers"
	"github.com/ucl-arc-tre/portal/internal/testutils/mockdb"
	"github.com/ucl-arc-tre/portal/internal/types"
	"gorm.io/gorm"
)

type redcapFixture struct {
	db      *gorm.DB
	svc     *Service
	mock    *mockcontrollers.MockRedcap
	user    types.User
	project types.Project
	row     types.ProjectSensitiveRedcap
}

func newRedcapFixture(t *testing.T, status types.ProjectSensitiveRedcapStatus) *redcapFixture {
	t.Helper()
	db := mockdb.NewTestDBSchema(t, migrate)
	graceful.SetDBForTesting(db)

	user := types.User{Username: "owner@testIntegration.com"}
	require.NoError(t, db.Create(&user).Error)
	study := types.Study{
		OwnerUserID:                user.ID,
		Title:                      "Study",
		DataControllerOrganisation: "UCL",
		ApprovalStatus:             types.StudyApprovalStatusIncomplete,
	}
	require.NoError(t, db.Create(&study).Error)
	env := types.Environment{Name: environments.SensitiveRedCap, Tier: 3}
	require.NoError(t, db.Create(&env).Error)
	project := types.Project{Name: "redcapproj", CreatorUserID: user.ID, StudyID: study.ID, EnvironmentID: env.ID}
	require.NoError(t, db.Create(&project).Error)
	row := types.ProjectSensitiveRedcap{ProjectID: project.ID, Status: status}
	require.NoError(t, db.Create(&row).Error)

	redcapMock := new(mockcontrollers.MockRedcap)
	return &redcapFixture{
		db:      db,
		svc:     &Service{db: db, redcap: redcapMock},
		mock:    redcapMock,
		user:    user,
		project: project,
		row:     row,
	}
}

func (f *redcapFixture) reload(t *testing.T) types.ProjectSensitiveRedcap {
	t.Helper()
	var row types.ProjectSensitiveRedcap
	require.NoError(t, f.db.First(&row, "id = ?", f.row.ID).Error)
	return row
}

func (f *redcapFixture) expectCreate(pid int, err error) {
	f.mock.On("CreateProject", mock.Anything, redcap.ProjectSpec{
		Title:           f.project.Name,
		PortalProjectID: f.project.ID,
	}).Return(pid, err)
}

func (f *redcapFixture) create() (*types.ProjectSensitiveRedcap, error) {
	return f.svc.CreateProjectSensitiveRedcapInRedcap(context.Background(), f.user, f.project.ID)
}

func TestIntegration_CreateProjectSensitiveRedcapInRedcap_Success(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)
	assert.Nil(t, f.reload(t).RedcapProjectID)
	f.expectCreate(42, nil)

	project, err := f.create()

	require.NoError(t, err)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusDeployed, project.Status)
	require.NotNil(t, project.RedcapProjectID)
	assert.Equal(t, 42, *project.RedcapProjectID)
	assert.Empty(t, project.CreationError)
	f.mock.AssertNumberOfCalls(t, "CreateProject", 1)

	var event types.AuditEvent
	require.NoError(t, f.db.Where("user_id = ?", f.user.ID).First(&event).Error)
	assert.Contains(t, event.Body, "REDCap project ID 42")
}

func TestIntegration_CreateProjectSensitiveRedcapInRedcap_NotCreatedCanRetry(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)
	f.mock.On("CreateProject", mock.Anything, mock.Anything).
		Return(0, fmt.Errorf("%w: HTTP 403: no permission", redcap.ErrNotCreated)).Once()

	_, err := f.create()

	require.ErrorIs(t, err, types.ErrServerError)
	row := f.reload(t)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusIncomplete, row.Status)
	assert.Contains(t, row.CreationError, "HTTP 403")
	assert.Nil(t, row.RedcapProjectID)

	// The user can retry, and a successful retry clears the error
	f.expectCreate(7, nil)
	project, err := f.create()
	require.NoError(t, err)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusDeployed, project.Status)
	assert.Empty(t, project.CreationError)
	f.mock.AssertNumberOfCalls(t, "CreateProject", 2)
}

func TestIntegration_CreateProjectSensitiveRedcapInRedcap_OutcomeUnknownFails(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)
	f.expectCreate(0, fmt.Errorf("%w: timeout", redcap.ErrOutcomeUnknown))

	_, err := f.create()

	require.ErrorIs(t, err, types.ErrServerError)
	row := f.reload(t)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusFailed, row.Status)
	assert.Contains(t, row.CreationError, "timeout")

	// No automatic or user retry once the outcome is unknown
	_, err = f.create()
	require.ErrorIs(t, err, types.ErrInvalidObject)
	f.mock.AssertNumberOfCalls(t, "CreateProject", 1)
}

func TestIntegration_CreateProjectSensitiveRedcapInRedcap_OnlyFromIncomplete(t *testing.T) {
	for _, status := range []types.ProjectSensitiveRedcapStatus{
		types.ProjectSensitiveRedcapStatusCreating,
		types.ProjectSensitiveRedcapStatusDeployed,
		types.ProjectSensitiveRedcapStatusFailed,
	} {
		t.Run(string(status), func(t *testing.T) {
			f := newRedcapFixture(t, status)

			_, err := f.create()

			require.ErrorIs(t, err, types.ErrInvalidObject)
			assert.Equal(t, status, f.reload(t).Status)
			f.mock.AssertNotCalled(t, "CreateProject", mock.Anything, mock.Anything)
		})
	}
}

func TestIntegration_CreateProjectSensitiveRedcapInRedcap_ConcurrentRequestsCreateOnce(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)
	f.expectCreate(42, nil)

	const requests = 5
	errs := make([]error, requests)
	var wg sync.WaitGroup
	for i := range requests {
		wg.Go(func() {
			_, errs[i] = f.create()
		})
	}
	wg.Wait()

	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
		} else {
			assert.ErrorIs(t, err, types.ErrInvalidObject)
		}
	}
	assert.Equal(t, 1, succeeded)
	f.mock.AssertNumberOfCalls(t, "CreateProject", 1)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusDeployed, f.reload(t).Status)
}

func TestIntegration_CreateProjectSensitiveRedcapInRedcap_DuplicateRedcapIDFails(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)
	// Another Portal project already holds REDCap project ID 42
	other := types.Project{Name: "otherproj", CreatorUserID: f.user.ID, StudyID: f.project.StudyID, EnvironmentID: f.project.EnvironmentID}
	require.NoError(t, f.db.Create(&other).Error)
	taken := 42
	require.NoError(t, f.db.Create(&types.ProjectSensitiveRedcap{
		ProjectID: other.ID, Status: types.ProjectSensitiveRedcapStatusDeployed, RedcapProjectID: &taken,
	}).Error)
	f.expectCreate(42, nil)

	_, err := f.create()

	require.ErrorIs(t, err, types.ErrServerError)
	row := f.reload(t)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusFailed, row.Status)
	assert.Nil(t, row.RedcapProjectID)
	assert.Contains(t, row.CreationError, "created REDCap project 42")
}

func TestIntegration_CreateProjectSensitiveRedcapInRedcap_NotFound(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)

	_, err := f.svc.CreateProjectSensitiveRedcapInRedcap(context.Background(), f.user, uuid.New())
	require.ErrorIs(t, err, types.ErrNotFound)

	// A soft-deleted Portal project is not found either
	require.NoError(t, f.db.Delete(&f.project).Error)
	_, err = f.create()
	require.ErrorIs(t, err, types.ErrNotFound)
	f.mock.AssertNotCalled(t, "CreateProject", mock.Anything, mock.Anything)
}

func TestIntegration_UpdateProjectSensitiveRedcap_BlockedWhileCreatingOrFailed(t *testing.T) {
	for _, status := range []types.ProjectSensitiveRedcapStatus{
		types.ProjectSensitiveRedcapStatusCreating,
		types.ProjectSensitiveRedcapStatusFailed,
	} {
		t.Run(string(status), func(t *testing.T) {
			f := newRedcapFixture(t, status)
			f.svc.environments = environments.New()

			err := f.svc.UpdateProjectSensitiveRedcap(f.user, f.project.ID, openapi.ProjectSensitiveREDCapUpdate{Description: "new description", AssetIds: []string{}})

			var clientErr *types.ErrClientInvalidObject
			require.ErrorAs(t, err, &clientErr)
		})
	}
}

func TestIntegration_Projects_IncludesSensitiveRedcapStatus(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusDeployed)

	projects, err := f.svc.Projects(QueryParams{Limit: 10}, nil, f.project.ID)

	require.NoError(t, err)
	require.Len(t, projects, 1)
	assert.Equal(t, string(environments.SensitiveRedCap), projects[0].EnvironmentName)
	assert.Equal(t, string(types.ProjectSensitiveRedcapStatusDeployed), projects[0].Status)
}
