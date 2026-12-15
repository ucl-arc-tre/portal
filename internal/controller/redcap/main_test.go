package redcap

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/ucl-arc-tre/portal/internal/testutils/fakeredcap"
)

const testTimeout = 100 * time.Millisecond

func newSpec() ProjectSpec {
	return ProjectSpec{Title: "myproject", PortalProjectID: uuid.New()}
}

func TestCreateProject(t *testing.T) {
	tests := []struct {
		mode         fakeredcap.Mode
		wantErr      error
		wantProjects int
	}{
		{mode: fakeredcap.ModeOK, wantErr: nil, wantProjects: 1},
		{mode: fakeredcap.ModeError, wantErr: ErrNotCreated, wantProjects: 0},
		{mode: fakeredcap.ModeTimeout, wantErr: ErrOutcomeUnknown, wantProjects: 0},
		{mode: fakeredcap.ModeExportFail, wantErr: ErrOutcomeUnknown, wantProjects: 1},
	}
	for _, tt := range tests {
		t.Run(string(tt.mode), func(t *testing.T) {
			fake, server := fakeredcap.NewServer(t)
			fake.SetMode(tt.mode)
			client := newController(server.URL, fakeredcap.SuperToken, testTimeout)
			spec := newSpec()

			id, err := client.CreateProject(context.Background(), spec)

			assert.Equal(t, 1, fake.CreateCalls())
			projects := fake.Projects()
			assert.Len(t, projects, tt.wantProjects)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, projects[0].ID, id)
			assert.Equal(t, spec.Title, projects[0].Title)
			assert.Equal(t, PurposeResearch, projects[0].Purpose)
			assert.Contains(t, projects[0].Notes, spec.PortalProjectID.String())
		})
	}
}

func TestCreateProject_ReturnsEachProjectsID(t *testing.T) {
	_, server := fakeredcap.NewServer(t)
	client := newController(server.URL, fakeredcap.SuperToken, testTimeout)

	first, err := client.CreateProject(context.Background(), newSpec())
	require.NoError(t, err)
	second, err := client.CreateProject(context.Background(), newSpec())
	require.NoError(t, err)
	assert.NotEqual(t, first, second)
}

func TestCreateProject_WrongSuperToken(t *testing.T) {
	fake, server := fakeredcap.NewServer(t)
	client := newController(server.URL, "WRONG", testTimeout)

	_, err := client.CreateProject(context.Background(), newSpec())

	require.ErrorIs(t, err, ErrNotCreated)
	assert.Contains(t, err.Error(), "HTTP 403:")
	assert.Empty(t, fake.Projects())
}

func TestCreateProject_ConnectionRefused(t *testing.T) {
	_, server := fakeredcap.NewServer(t)
	url := server.URL
	server.Close()
	client := newController(url, fakeredcap.SuperToken, testTimeout)

	_, err := client.CreateProject(context.Background(), newSpec())

	require.ErrorIs(t, err, ErrNotCreated)
}
