//go:build integration

package projects

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/ucl-arc-tre/portal/internal/controller/redcap"
	"github.com/ucl-arc-tre/portal/internal/graceful"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/web"
	"github.com/ucl-arc-tre/portal/internal/rbac"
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

// endCooldown backdates the last failure so the deploy cooldown has elapsed
func (f *redcapFixture) endCooldown(t *testing.T) {
	t.Helper()
	require.NoError(t, f.db.Model(&types.ProjectSensitiveRedcap{}).Where("id = ?", f.row.ID).
		Update("deploy_failed_at", time.Now().Add(-redcapDeployCooldown-time.Second)).Error)
}

func (f *redcapFixture) expectCreate(pid int, err error) {
	f.mock.On("CreateProject", mock.Anything, redcap.ProjectSpec{
		Title:           f.project.Name,
		PortalProjectID: f.project.ID,
	}).Return(pid, err)
}

func (f *redcapFixture) deploy() (*types.ProjectSensitiveRedcap, error) {
	return f.svc.DeployProjectSensitiveRedcapInRedcap(context.Background(), f.user, f.project.ID)
}

func TestIntegration_DeployProjectSensitiveRedcapInRedcap_Success(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)
	assert.Nil(t, f.reload(t).RedcapProjectID)
	f.expectCreate(42, nil)

	project, err := f.deploy()

	require.NoError(t, err)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusDeployed, project.Status)
	require.NotNil(t, project.RedcapProjectID)
	assert.Equal(t, 42, *project.RedcapProjectID)
	assert.Nil(t, project.DeployFailedAt)
	f.mock.AssertNumberOfCalls(t, "CreateProject", 1)

	var event types.AuditEvent
	require.NoError(t, f.db.Where("user_id = ?", f.user.ID).First(&event).Error)
	assert.Contains(t, event.Body, "REDCap project ID 42")
}

func TestIntegration_DeployProjectSensitiveRedcapInRedcap_NotCreatedCanRetry(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)
	f.mock.On("CreateProject", mock.Anything, mock.Anything).
		Return(0, fmt.Errorf("%w: HTTP 403: no permission", redcap.ErrNotCreated)).Once()

	_, err := f.deploy()

	require.ErrorIs(t, err, types.ErrServerError)
	row := f.reload(t)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusIncomplete, row.Status)
	assert.Nil(t, row.RedcapProjectID)
	require.NotNil(t, row.DeployFailedAt)

	// The user can retry once the cooldown has passed, and a successful retry clears the error
	f.endCooldown(t)
	f.expectCreate(7, nil)
	project, err := f.deploy()
	require.NoError(t, err)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusDeployed, project.Status)
	assert.Nil(t, project.DeployFailedAt)
	f.mock.AssertNumberOfCalls(t, "CreateProject", 2)
}

func TestIntegration_DeployProjectSensitiveRedcapInRedcap_OutcomeUnknownFails(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)
	f.expectCreate(0, fmt.Errorf("%w: timeout", redcap.ErrOutcomeUnknown))

	_, err := f.deploy()

	require.ErrorIs(t, err, types.ErrServerError)
	row := f.reload(t)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusIncomplete, row.Status)
	assert.NotNil(t, row.DeployFailedAt)
}

func TestIntegration_DeployProjectSensitiveRedcapInRedcap_CooldownAfterFailure(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)
	f.mock.On("CreateProject", mock.Anything, mock.Anything).
		Return(0, fmt.Errorf("%w: HTTP 403: no permission", redcap.ErrNotCreated)).Once()

	_, err := f.deploy()
	require.ErrorIs(t, err, types.ErrServerError)

	// An immediate retry is refused without calling REDCap
	_, err = f.deploy()
	clientErr, ok := errors.AsType[*types.ErrClientInvalidObject](err)
	require.True(t, ok, "expected client error, got %v", err)
	assert.Contains(t, clientErr.ClientReadableReason, "please wait")
	row := f.reload(t)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusIncomplete, row.Status)
	assert.NotNil(t, row.DeployFailedAt)
	f.mock.AssertNumberOfCalls(t, "CreateProject", 1)
}

func TestIntegration_DeployProjectSensitiveRedcapInRedcap_OnlyFromIncomplete(t *testing.T) {
	for _, status := range []types.ProjectSensitiveRedcapStatus{
		types.ProjectSensitiveRedcapStatusDeployed,
	} {
		t.Run(string(status), func(t *testing.T) {
			f := newRedcapFixture(t, status)

			_, err := f.deploy()

			require.ErrorIs(t, err, types.ErrInvalidObject)
			assert.Equal(t, status, f.reload(t).Status)
			f.mock.AssertNotCalled(t, "CreateProject", mock.Anything, mock.Anything)
		})
	}
}

func TestIntegration_DeployProjectSensitiveRedcapInRedcap_ConcurrentRequestsCreateOnce(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)
	f.expectCreate(42, nil)

	const requests = 5
	errs := make([]error, requests)
	var wg sync.WaitGroup
	for i := range requests {
		wg.Go(func() {
			_, errs[i] = f.deploy()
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

func TestIntegration_DeployProjectSensitiveRedcapInRedcap_NotFound(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)

	_, err := f.svc.DeployProjectSensitiveRedcapInRedcap(context.Background(), f.user, uuid.New())
	require.ErrorIs(t, err, types.ErrNotFound)

	// A soft-deleted Portal project is not found either
	require.NoError(t, f.db.Delete(&f.project).Error)
	_, err = f.deploy()
	require.ErrorIs(t, err, types.ErrNotFound)
	f.mock.AssertNotCalled(t, "CreateProject", mock.Anything, mock.Anything)
}

// A second request must be refused straight away, not wait for the REDCap call of the first
func TestIntegration_DeployProjectSensitiveRedcapInRedcap_RefusedWhileInFlight(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)
	started, release := make(chan struct{}), make(chan struct{})
	f.mock.On("CreateProject", mock.Anything, mock.Anything).
		Run(func(mock.Arguments) {
			close(started)
			<-release
		}).Return(42, nil).Once()

	first := make(chan error, 1)
	go func() {
		_, err := f.deploy()
		first <- err
	}()
	select {
	case <-started:
	case err := <-first:
		t.Fatalf("first request returned without calling REDCap: %v", err)
	}

	second := make(chan error, 1)
	go func() {
		_, err := f.deploy()
		second <- err
	}()
	select {
	case err := <-second:
		assert.ErrorIs(t, err, types.ErrInvalidObject)
	case <-time.After(5 * time.Second):
		t.Error("second request blocked on the in-flight deployment")
	}

	close(release)
	require.NoError(t, <-first)
	f.mock.AssertNumberOfCalls(t, "CreateProject", 1)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusDeployed, f.reload(t).Status)
}

func TestIntegration_DeployProjectSensitiveRedcapInRedcap_PanicLeavesProjectDeployable(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)
	f.mock.On("CreateProject", mock.Anything, mock.Anything).
		Run(func(mock.Arguments) { panic("interrupted") }).Return(0, nil).Once()

	require.PanicsWithValue(t, "interrupted", func() {
		_, _ = f.deploy()
	})
	assert.Equal(t, types.ProjectSensitiveRedcapStatusIncomplete, f.reload(t).Status)

	// The lock was released, so the project can be deployed
	f.expectCreate(42, nil)
	project, err := f.deploy()
	require.NoError(t, err)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusDeployed, project.Status)
}

func TestIntegration_DeployProjectSensitiveRedcapInRedcap_RecordingFailureIsStored(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusIncomplete)
	// Another Portal project already holds REDCap project ID 42, so recording it violates the unique index
	other := types.Project{Name: "otherproj", CreatorUserID: f.user.ID, StudyID: f.project.StudyID, EnvironmentID: f.project.EnvironmentID}
	require.NoError(t, f.db.Create(&other).Error)
	taken := 42
	require.NoError(t, f.db.Create(&types.ProjectSensitiveRedcap{
		ProjectID: other.ID, Status: types.ProjectSensitiveRedcapStatusDeployed, RedcapProjectID: &taken,
	}).Error)
	f.expectCreate(42, nil)

	_, err := f.deploy()

	require.ErrorIs(t, err, types.ErrServerError)
	row := f.reload(t)
	assert.Equal(t, types.ProjectSensitiveRedcapStatusIncomplete, row.Status)
	assert.Nil(t, row.RedcapProjectID)
	assert.NotNil(t, row.DeployFailedAt)
}

func TestIntegration_Projects_IncludesSensitiveRedcapStatus(t *testing.T) {
	f := newRedcapFixture(t, types.ProjectSensitiveRedcapStatusDeployed)

	projects, err := f.svc.Projects(QueryParams{Limit: 10}, nil, f.project.ID)

	require.NoError(t, err)
	require.Len(t, projects, 1)
	assert.Equal(t, string(environments.SensitiveRedCap), projects[0].EnvironmentName)
	assert.Equal(t, string(types.ProjectSensitiveRedcapStatusDeployed), projects[0].Status)
}

func TestIntegration_RedcapAccess(t *testing.T) {
	svc, study, creator, treEnv, _ := setupProjectTRETest(t)
	db := svc.db

	redcapEnv := types.Environment{Name: environments.SensitiveRedCap, Tier: 3}
	require.NoError(t, db.Create(&redcapEnv).Error)

	createRedcapProject := func(name string, status types.ProjectSensitiveRedcapStatus, pid *int, linkedTREs ...*types.ProjectTRE) types.ProjectSensitiveRedcap {
		t.Helper()
		project := types.Project{Name: name, StudyID: study.ID, CreatorUserID: creator.ID, EnvironmentID: redcapEnv.ID}
		require.NoError(t, db.Create(&project).Error)
		row := types.ProjectSensitiveRedcap{ProjectID: project.ID, Status: status, RedcapProjectID: pid}
		require.NoError(t, db.Create(&row).Error)
		if len(linkedTREs) > 0 {
			require.NoError(t, db.Model(&row).Association("ProjectsTRE").Append(linkedTREs))
		}
		return row
	}
	deployed := types.ProjectSensitiveRedcapStatusDeployed

	// Live TRE projects
	treMulti := createTREProject(t, db, "tremulti", study, creator, treEnv, types.ProjectTREStatusDeployed)
	treShared := createTREProject(t, db, "treshared", study, creator, treEnv, types.ProjectTREStatusPendingCreation)
	createTREProject(t, db, "trenolinks", study, creator, treEnv, types.ProjectTREStatusDeployed)
	trePendDel := createTREProject(t, db, "trependdel", study, creator, treEnv, types.ProjectTREStatusPendingDeletion)

	// TRE projects that are not live
	treIncomplete := createTREProject(t, db, "treincomplete", study, creator, treEnv, types.ProjectTREStatusIncomplete)
	treDeleted := createTREProject(t, db, "tredeleted", study, creator, treEnv, types.ProjectTREStatusDeleted)
	treSoftDeleted := createTREProject(t, db, "tresoftdeleted", study, creator, treEnv, types.ProjectTREStatusDeployed)
	require.NoError(t, db.Where("id = ?", treSoftDeleted.ProjectID).Delete(&types.Project{}).Error)

	// Deployed REDCap projects granting access; pid 15 is inserted first to check sorting
	createRedcapProject("redcap15", deployed, new(15), treMulti, trePendDel)
	createRedcapProject("redcap12", deployed, new(12), treMulti, treShared, treIncomplete, treDeleted, treSoftDeleted)

	// REDCap projects that must not grant access
	createRedcapProject("redcapincomplete", types.ProjectSensitiveRedcapStatusIncomplete, nil, treMulti)
	createRedcapProject("redcapincompletewithpid", types.ProjectSensitiveRedcapStatusIncomplete, new(77), treMulti)
	softDeletedRow := createRedcapProject("redcapsoftdeletedrow", deployed, new(99), treMulti)
	require.NoError(t, db.Delete(&softDeletedRow).Error)
	softDeletedProject := createRedcapProject("redcapsoftdeletedproject", deployed, new(98), treShared)
	require.NoError(t, db.Where("id = ?", softDeletedProject.ProjectID).Delete(&types.Project{}).Error)

	access, err := svc.SensitiveRedcapAccess()

	require.NoError(t, err)
	assert.Equal(t, ProjectTRERedcapAccess{
		"tremulti":   {12, 15}, // linked to pids 15 and 12 (inserted in that order): sorted
		"treshared":  {12},     // pid 12 is also linked here: one REDCap project → many TRE projects
		"trenolinks": {},       // live but unlinked: present with an empty list
		"trependdel": {15},     // pending-deletion is still live
	}, access)
	assert.NotNil(t, access["trenolinks"], "unlinked TRE projects must get a non-nil empty list")
}

func TestIntegration_UpdateProjectSensitiveRedcap_AuditsLinkChanges(t *testing.T) {
	rbac.ResetEnforcerForTesting() // bind the enforcer to this test's database, not an earlier test's closed one
	svc, study, creator, treEnv, _ := setupProjectTRETest(t)
	db := svc.db
	svc.environments = environments.New()

	redcapEnv := types.Environment{Name: environments.SensitiveRedCap, Tier: 3}
	require.NoError(t, db.Create(&redcapEnv).Error)
	project := types.Project{Name: "redcaplinks", StudyID: study.ID, CreatorUserID: creator.ID, EnvironmentID: redcapEnv.ID}
	require.NoError(t, db.Create(&project).Error)
	require.NoError(t, db.Create(&types.ProjectSensitiveRedcap{ProjectID: project.ID}).Error)

	treA := createTREProject(t, db, "trea", study, creator, treEnv, types.ProjectTREStatusDeployed)
	treB := createTREProject(t, db, "treb", study, creator, treEnv, types.ProjectTREStatusDeployed)
	_, err := rbac.AddStudyOwnerRole(*creator, study.ID)
	require.NoError(t, err)
	for _, tre := range []*types.ProjectTRE{treA, treB} {
		_, err := rbac.AddProjectTreOwnerRole(study.ID, tre.ProjectID)
		require.NoError(t, err)
	}

	update := func(description string, treProjectIds ...uuid.UUID) {
		t.Helper()
		ids := []string{}
		for _, id := range treProjectIds {
			ids = append(ids, id.String())
		}
		require.NoError(t, svc.UpdateProjectSensitiveRedcap(*creator, project.ID, openapi.ProjectSensitiveRedcapUpdate{
			Description:   description,
			AssetIds:      []string{},
			ProjectTreIds: ids,
			ProjectDshIds: []string{},
		}))
	}
	linkEvents := func() []types.AuditEvent {
		t.Helper()
		events := []types.AuditEvent{}
		require.NoError(t, db.Where("body LIKE ?", "Linked projects for REDCap project%").Order("created_at").Find(&events).Error)
		return events
	}

	update("one", treA.ProjectID)
	events := linkEvents()
	require.Len(t, events, 1)
	assert.Equal(t, creator.ID, events[0].UserID)
	assert.Equal(t, project.ID, events[0].Object.ID)
	assert.Equal(t, fmt.Sprintf("Linked projects for REDCap project 'redcaplinks':\nTRE: 'trea' (%s).\nDSH: none.", treA.ProjectID), events[0].Body)

	update("same links, new description", treA.ProjectID)
	assert.Len(t, linkEvents(), 1, "an update that keeps the same links must not log a link change")

	update("swap", treB.ProjectID)
	events = linkEvents()
	require.Len(t, events, 2)
	assert.Equal(t, fmt.Sprintf("Linked projects for REDCap project 'redcaplinks':\nTRE: 'treb' (%s).\nDSH: none.", treB.ProjectID), events[1].Body)

	update("unlink all")
	events = linkEvents()
	require.Len(t, events, 3)
	assert.Equal(t, "Linked projects for REDCap project 'redcaplinks':\nTRE: none.\nDSH: none.", events[2].Body)
}
