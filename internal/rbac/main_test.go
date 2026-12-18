package rbac

import (
	"testing"

	"github.com/casbin/casbin/v3"
	fileadapter "github.com/casbin/casbin/v3/persist/file-adapter"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/ucl-arc-tre/portal/internal/types"
)

var (
	adapter = fileadapter.NewAdapter("testdata/policy.csv")
)

func TestRBAC(t *testing.T) {
	enforcer = must(casbin.NewSyncedEnforcer(makeCasbinModel(), adapter))
	bob := makeUser("3843ed01-1cb0-4cc8-a2fc-3556cc8f393a")
	alice := makeUser("8ef0d19b-370c-40a6-a3ef-399dbebbbc8f")

	roles, err := Roles(bob)
	assert.NoError(t, err)
	assert.Equal(t, Admin, roles[0])
	assert.True(t, must(HasRole(bob, Admin)))
	assert.True(t, must(HasAnyListedRole(bob, Admin)))
	assert.True(t, must(HasAnyListedRole(bob, Admin, Base)))
	assert.False(t, must(HasAnyListedRole(bob, IGOpsStaff)))

	addedBaseRole, err := AddRole(bob, Base)
	assert.NoError(t, err)
	assert.True(t, addedBaseRole)
	assert.Len(t, must(Roles(bob)), 2)

	removedRole, err := RemoveRole(bob, Base)
	assert.NoError(t, err)
	assert.True(t, removedRole)
	assert.Len(t, must(Roles(bob)), 1)

	studyId := uuid.MustParse("ec4078c6-b886-449f-8cc8-2954308ccb0c")
	addedStudyRole, err := AddStudyOwnerRole(bob, studyId)
	assert.NoError(t, err)
	assert.True(t, addedStudyRole)
	bobStudyIDsWithOwnerRole, err := StudyIDsWithRole(bob, StudyOwner)
	assert.NoError(t, err)
	assert.Equal(t, studyId, bobStudyIDsWithOwnerRole[0])

	aliceStudyIDsWithOwnerRole, err := StudyIDsWithRole(alice, StudyOwner)
	assert.NoError(t, err)
	assert.Len(t, aliceStudyIDsWithOwnerRole, 0)
}

func TestGrantIAAAfterAgreement(t *testing.T) {
	previous := enforcer
	t.Cleanup(func() { enforcer = previous })
	enforcer = must(casbin.NewSyncedEnforcer(makeCasbinModel()))
	user := makeUser(uuid.NewString())
	study := types.Study{StudyAdmins: []types.StudyAdmin{{UserID: user.ID}}}

	require.NoError(t, AddIAARole(user, study))
	assert.False(t, must(HasRole(user, InformationAssetAdministrator)))

	_, err := AddRole(user, ApprovedStaffResearcher)
	require.NoError(t, err)
	require.NoError(t, AddIAARole(user, types.Study{}))
	assert.False(t, must(HasRole(user, InformationAssetAdministrator)))

	require.NoError(t, AddIAARole(user, study))
	assert.True(t, must(HasRole(user, InformationAssetAdministrator)))
}

func TestKeyMatch2(t *testing.T) {
	assert.True(t, KeyMatch2("/foo/bar", "/foo/*"))
	assert.False(t, KeyMatch2("/foo/bar", "/foo"))
	assert.True(t, KeyMatch2("/foo/fa675287-9803-4146-9c36-9521b1ef2d14", "/foo/:id"))
	assert.False(t, KeyMatch2("/foo/some-not-uuid", "/foo/:id"))
	assert.False(t, KeyMatch2("/foo/fa675287-9803-4146-9c36-9521b1ef2d14", "/foo/bar"))
	assert.False(t, KeyMatch2("/foo/fa675287-9803-4146-9c36-9521b1ef2d14/bar", "/foo/:id"))
}

func makeUser(id string) types.User {
	return types.User{Model: types.Model{ID: uuid.MustParse(id)}}
}
