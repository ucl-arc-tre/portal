package rbac

import (
	"fmt"
	"testing"

	"github.com/casbin/casbin/v3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSensitiveRedcapCreateInRedcapAccess(t *testing.T) {
	enforcer = must(casbin.NewSyncedEnforcer(makeCasbinModel()))
	studyOwner := makeUser("0b3c8e4e-5d0a-4a43-9f63-0a5a4c1f3b11")
	otherUser := makeUser("5f2b7c6a-1e9d-4c8b-8a7e-2d4f6b9c0e22")
	studyId, projectId, otherProjectId := uuid.New(), uuid.New(), uuid.New()

	_, err := AddStudyOwnerRole(studyOwner, studyId)
	require.NoError(t, err)
	_, err = AddProjectSensitiveRedcapOwnerRole(studyId, projectId)
	require.NoError(t, err)

	createPath := func(id uuid.UUID) string { return fmt.Sprintf("/projects/sensitiveredcap/%s/create", id) }
	allowed := func(userId, path string) bool { return must(enforcer.Enforce(userId, path, string(WriteAction))) }

	assert.True(t, allowed(studyOwner.ID.String(), createPath(projectId)), "study owner inherits project ownership")
	assert.False(t, allowed(otherUser.ID.String(), createPath(projectId)), "non-owner must be forbidden")
	assert.False(t, allowed(studyOwner.ID.String(), createPath(otherProjectId)), "ownership is per project")
}
