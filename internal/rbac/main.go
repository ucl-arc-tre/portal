package rbac

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
	"github.com/casbin/casbin/v3/util"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/web"
	"github.com/ucl-arc-tre/portal/internal/types"
	"gorm.io/gorm"
)

const (
	Admin                         = ConfigRolename(openapi.AuthRolesAdmin)                   // Global admin on everything
	Base                          = RoleName(openapi.AuthRolesBase)                          // Most restricted role possible
	Staff                         = RoleName(openapi.AuthRolesStaff)                         // Staff member at the institution
	ApprovedResearcher            = RoleName(openapi.AuthRolesApprovedResearcher)            // Trained and attested user
	ApprovedStaffResearcher       = RoleName(openapi.AuthRolesApprovedStaffResearcher)       // Member of staff at the institution thats also an approved researcher
	InformationAssetOwner         = RoleName(openapi.AuthRolesInformationAssetOwner)         // Has agreed to the study owner agreement for at least one study
	InformationAssetAdministrator = RoleName(openapi.AuthRolesInformationAssetAdministrator) // Has agreed to the study administrator agreement for at least one study
	TreOpsStaff                   = ConfigRolename(openapi.AuthRolesTreOpsStaff)             // Lesser admin role for tre ops staff
	IGOpsStaff                    = ConfigRolename(openapi.AuthRolesIgOpsStaff)              // Information governance operations staff
	IGAdmin                       = ConfigRolename(openapi.AuthRolesIgAdmin)                 // Information governance administrator
	DSHOpsStaff                   = ConfigRolename(openapi.AuthRolesDshOpsStaff)             // Data Safe Haven operations staff

	ReadAction  = Action("read")
	WriteAction = Action("write")
)

var (
	ConfigRoleNames = []ConfigRolename{Admin, TreOpsStaff, IGOpsStaff, IGAdmin, DSHOpsStaff}
)

var enforcer *casbin.SyncedEnforcer

// Get a casbin policy enforcer. Singleton is initialised if not already
func NewEnforcer(db *gorm.DB) *casbin.SyncedEnforcer {
	if enforcer != nil {
		return enforcer
	}
	log.Debug().Msg("Creating casbin enforcer")
	adapter := must(gormadapter.NewAdapterByDB(db))
	enforcer = must(casbin.NewSyncedEnforcer(makeCasbinModel(), adapter))
	enforcer.EnableAutoSave(true) //  Auto persist a policy rule when it's added or removed
	enforcer.AddNamedMatchingFunc("g", "KeyMatch2", KeyMatch2)
	return enforcer
}

// ResetEnforcerForTesting drops the enforcer so that the next Init binds a new one to the current database.
// Integration tests each get their own database, which is closed when the test ends.
func ResetEnforcerForTesting() {
	log.Warn().Msg("Resetting the casbin enforcer for testing")
	enforcer = nil
}

// Add a role for a user. Returns if the role was added
func AddRole(user types.User, role RoleName) (bool, error) {
	roleAdded, err := enforcer.AddRoleForUser(user.ID.String(), string(role))
	return roleAdded, types.NewErrServerError(err)
}

// Add a child role to a parent role
func AddChildRole(parentRole RoleName, childRole RoleName) (bool, error) {
	roleAdded, err := enforcer.AddRoleForUser(string(parentRole), string(childRole))
	return roleAdded, types.NewErrServerError(err)
}

// IsStudyOwner reports whether the user has the owner role for the study.
func IsStudyOwner(user types.User, studyId uuid.UUID) (bool, error) {
	return HasRole(user, makeStudyOwnerRole(studyId).RoleName())
}

func RemoveStudyOwnerRole(user types.User, studyId uuid.UUID) (bool, error) {
	return RemoveRole(user, makeStudyOwnerRole(studyId).RoleName())
}

// Add a study role for a user
func AddStudyOwnerRole(user types.User, studyId uuid.UUID) (bool, error) {
	roleName := makeStudyOwnerRole(studyId).RoleName()
	policies := []Policy{
		{
			RoleName: roleName,
			Action:   "*",
			Resource: fmt.Sprintf("/studies/%v", studyId),
		},
		{
			RoleName: roleName,
			Action:   "*",
			Resource: fmt.Sprintf("/studies/%v/*", studyId),
		},
	}
	for _, policy := range policies {
		if _, err := addPolicy(enforcer, policy); err != nil {
			return false, err
		}
	}
	return AddRole(user, roleName)
}

// Get Study IDs from RBAC where a user has a role
func StudyIDsWithRole(user types.User, studyRoleName StudyRoleName) ([]uuid.UUID, error) {
	roles, err := Roles(user)
	if err != nil {
		return []uuid.UUID{}, err
	}
	studyIDs := []uuid.UUID{}
	for _, role := range roles {
		if isStudyRole(role) {
			studyRole := mustMakeStudyRole(role)
			if studyRole.Name == studyRoleName {
				studyIDs = append(studyIDs, studyRole.StudyID)
			}
		}
	}
	return studyIDs, nil
}

// Add a project DSH owner role and add the role binding to
// the parent study role so study owners inherit a project owner role
func AddProjectDshOwnerRole(studyId uuid.UUID, projectId uuid.UUID) (bool, error) {
	return addProjectEnvOwnerRole("dsh", studyId, projectId)
}

// Add a project TRE owner role and add the role binding to
// the parent study role so study owners inherit a project owner role
func AddProjectTreOwnerRole(studyId uuid.UUID, projectId uuid.UUID) (bool, error) {
	return addProjectEnvOwnerRole("tre", studyId, projectId)
}

func addProjectEnvOwnerRole(env string, studyId uuid.UUID, projectId uuid.UUID) (bool, error) {
	projectOwnerRole := makeProjectOwnerRole(projectId)
	roleName := projectOwnerRole.RoleName()

	policies := []Policy{
		{
			RoleName: roleName,
			Action:   "*",
			Resource: fmt.Sprintf("/projects/%s/%v", env, projectId),
		},
		{
			RoleName: roleName,
			Action:   "*",
			Resource: fmt.Sprintf("/projects/%s/%v/*", env, projectId),
		},
	}

	for _, policy := range policies {
		if _, err := addPolicy(enforcer, policy); err != nil {
			return false, err
		}
	}

	studyOwnerRole := makeStudyOwnerRole(studyId)
	return AddChildRole(studyOwnerRole.RoleName(), projectOwnerRole.RoleName())
}

// Project IDs where a user has a role
func ProjectIDsWithRole(user types.User, projectRoleName ProjectRoleName) ([]uuid.UUID, error) {
	roles, err := Roles(user)
	if err != nil {
		return []uuid.UUID{}, err
	}
	projectIDs := []uuid.UUID{}
	for _, role := range roles {
		if isProjectRole(role) {
			projectRole := mustMakeProjectRole(role)
			if projectRole.Name == projectRoleName {
				projectIDs = append(projectIDs, projectRole.ProjectID)
			}
		}
	}
	return projectIDs, nil
}

// Remove a role for a user
func RemoveRole(user types.User, role RoleName) (bool, error) {
	roleRemoved, err := enforcer.DeleteRoleForUser(user.ID.String(), string(role))
	return roleRemoved, types.NewErrServerError(err)
}

// Get all roles of a user
func Roles(user types.User) ([]RoleName, error) {
	rawRoles, err := enforcer.GetImplicitRolesForUser(user.ID.String())
	if err != nil {
		return []RoleName{}, err
	}
	roles := []RoleName{}
	for _, rawRole := range rawRoles {
		roles = append(roles, RoleName(rawRole))
	}
	return roles, types.NewErrServerError(err)
}

// Does the user have a role?
func HasRole(user types.User, role RoleName) (bool, error) {
	roles, err := Roles(user)
	if err != nil {
		return false, err
	}
	return slices.Contains(roles, role), nil
}

// Does the user have any of the listed roles
func HasAnyListedRole(user types.User, required ...RoleName) (bool, error) {
	roles, err := Roles(user)
	if err != nil {
		return false, err
	}
	for _, requiredRole := range required {
		if slices.Contains(roles, requiredRole) {
			return true, nil
		}
	}
	return false, nil
}

func UserIdsWithRole(role RoleName) ([]uuid.UUID, error) {
	userIds, err := enforcer.GetUsersForRole(string(role))
	if err != nil {
		return nil, err
	}

	ids := []uuid.UUID{}
	for _, id := range userIds {
		uid := uuid.MustParse(id)
		ids = append(ids, uid)
	}

	return ids, types.NewErrServerError(err)
}

func makeCasbinModel() model.Model {
	return must(model.NewModelFromString(casbinModel))
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

var (
	keyMatch2Re = regexp.MustCompile(`:id`)
)

// KeyMatch2 determines whether key1 matches the pattern of key2 (similar to RESTful path), key2 can contain a *.
// For example, "/foo/bar" matches "/foo/*", "/fa675287-9803-4146-9c36-9521b1ef2d14" matches "/:id".
func KeyMatch2(key1 string, key2 string) bool {
	key2 = strings.ReplaceAll(key2, "/*", "/.*")
	key2 = keyMatch2Re.ReplaceAllString(key2, "$1[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$2")
	return util.RegexMatch(key1, "^"+key2+"$")
}

// See: https://casbin.org/docs/syntax-for-models and https://casbin.org/editor/
const casbinModel = `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub) && keyMatch2(r.obj, p.obj) && keyMatch(r.act, p.act)
`

// AddProjectSensitiveRedcapOwnerRole lets study owners inherit project ownership.
func AddProjectSensitiveRedcapOwnerRole(studyId uuid.UUID, projectId uuid.UUID) (bool, error) {
	return addProjectEnvOwnerRole("sensitiveredcap", studyId, projectId)
}
