package rbac

import (
	"github.com/casbin/casbin/v3"
	"github.com/rs/zerolog/log"
	"github.com/ucl-arc-tre/portal/internal/graceful"
)

// Initialise the RBAC with roles and users
func Init() {
	log.Info().Msg("Seeding roles and static user role bindings")
	enforcer := NewEnforcer(graceful.NewDB())
	seedPolicies(enforcer)
}

func seedPolicies(enforcer *casbin.SyncedEnforcer) {
	addBasePolicies(enforcer)
	addApprovedResearcherPolicies(enforcer)
	addAdminPolicy(enforcer)
	addTreOpsStaffPolicy(enforcer)
	addIgOpsStaffPolicy(enforcer)
	addIgAdminPolicy(enforcer)
	addDSHOpsStaffPolicy(enforcer)

	runMigrations()
}

func addBasePolicies(enforcer *casbin.SyncedEnforcer) {
	mustAddPolicies(enforcer,
		Policy{RoleName: Base, Resource: "/auth", Action: ReadAction},
		Policy{RoleName: Base, Resource: "/notifications", Action: ReadAction},
		Policy{RoleName: Base, Resource: "/notifications/:id", Action: WriteAction},
		Policy{RoleName: Base, Resource: "/notifications/:id/read", Action: WriteAction},
		Policy{RoleName: Base, Resource: "/notifications/read", Action: WriteAction},
		Policy{RoleName: Base, Resource: "/profile", Action: ReadAction},
		Policy{RoleName: Base, Resource: "/profile", Action: WriteAction},
		Policy{RoleName: Base, Resource: "/agreements/approved-researcher", Action: ReadAction},
		Policy{RoleName: Base, Resource: "/profile/agreements", Action: ReadAction},
		Policy{RoleName: Base, Resource: "/profile/agreements/:agreementId", Action: ReadAction},
		Policy{RoleName: Base, Resource: "/profile/agreements", Action: WriteAction},
		Policy{RoleName: Base, Resource: "/profile/training", Action: ReadAction},
		Policy{RoleName: Base, Resource: "/profile/training", Action: WriteAction},
		Policy{RoleName: Base, Resource: "/projects", Action: ReadAction},
		Policy{RoleName: Base, Resource: "/logout", Action: ReadAction},
		Policy{RoleName: Base, Resource: "/feedback", Action: WriteAction},
	)
}

func addApprovedResearcherPolicies(enforcer *casbin.SyncedEnforcer) {
	mustAddPolicies(enforcer,
		Policy{RoleName: ApprovedResearcher, Resource: "/studies", Action: ReadAction},
		Policy{RoleName: ApprovedResearcher, Resource: "/assets", Action: ReadAction},
		Policy{RoleName: ApprovedResearcher, Resource: "/contracts", Action: ReadAction},
		Policy{RoleName: ApprovedStaffResearcher, Resource: "/studies", Action: WriteAction},
		Policy{RoleName: ApprovedStaffResearcher, Resource: "/agreements/study-owner", Action: ReadAction},
		Policy{RoleName: ApprovedStaffResearcher, Resource: "/agreements/study-administrator", Action: ReadAction},

		Policy{RoleName: InformationAssetOwner, Resource: "/users/invite", Action: WriteAction},
		Policy{RoleName: InformationAssetAdministrator, Resource: "/users/invite", Action: WriteAction},

		Policy{RoleName: ApprovedStaffResearcher, Resource: "/users/lookup", Action: ReadAction},
		Policy{RoleName: ApprovedStaffResearcher, Resource: "/projects/tre", Action: ReadAction},
		Policy{RoleName: ApprovedStaffResearcher, Resource: "/projects/tre", Action: WriteAction},
		Policy{RoleName: ApprovedStaffResearcher, Resource: "/projects/sensitiveredcap", Action: ReadAction},
		Policy{RoleName: ApprovedStaffResearcher, Resource: "/projects/sensitiveredcap", Action: WriteAction},
		Policy{RoleName: ApprovedStaffResearcher, Resource: "/environments", Action: ReadAction},
	)
}

func addAdminPolicy(enforcer *casbin.SyncedEnforcer) {
	mustAddPolicies(enforcer, Policy{RoleName: Admin, Resource: "*", Action: "*"})
}

func addTreOpsStaffPolicy(enforcer *casbin.SyncedEnforcer) {
	mustAddPolicies(enforcer,
		Policy{RoleName: TreOpsStaff, Resource: "/users", Action: ReadAction},
		Policy{RoleName: TreOpsStaff, Resource: "/users/:id", Action: ReadAction},
		Policy{RoleName: TreOpsStaff, Resource: "/projects", Action: ReadAction},
		Policy{RoleName: TreOpsStaff, Resource: "/projects/tre/*", Action: ReadAction},
		Policy{RoleName: TreOpsStaff, Resource: "/projects/tre/admin/*", Action: WriteAction},
		Policy{RoleName: TreOpsStaff, Resource: "/tokens/tre", Action: ReadAction},
		Policy{RoleName: TreOpsStaff, Resource: "/tokens/tre", Action: WriteAction},
		Policy{RoleName: TreOpsStaff, Resource: "/tokens/tre/*", Action: ReadAction},
		Policy{RoleName: TreOpsStaff, Resource: "/tokens/tre/*", Action: WriteAction},
		Policy{RoleName: TreOpsStaff, Resource: "/studies", Action: ReadAction},
		Policy{RoleName: TreOpsStaff, Resource: "/studies/:id", Action: ReadAction},
		Policy{RoleName: TreOpsStaff, Resource: "/assets", Action: ReadAction},
		Policy{RoleName: TreOpsStaff, Resource: "/contracts", Action: ReadAction},
	)
}

// Information governance (IG) policies for operations staff and IG administrators
func igPolicies(roleName RoleName) []Policy {
	return []Policy{
		{RoleName: roleName, Resource: "/users", Action: ReadAction},
		{RoleName: roleName, Resource: "/users/:id", Action: ReadAction},
		{RoleName: roleName, Resource: "/users/:id/training", Action: WriteAction},
		{RoleName: roleName, Resource: "/users/:id/attributes", Action: WriteAction},
		{RoleName: roleName, Resource: "/users/metrics", Action: ReadAction},
		{RoleName: roleName, Resource: "/users/invite", Action: WriteAction},
		{RoleName: roleName, Resource: "/studies", Action: ReadAction},
		{RoleName: roleName, Resource: "/assets", Action: ReadAction},
		{RoleName: roleName, Resource: "/contracts", Action: ReadAction},
		{RoleName: roleName, Resource: "/studies/*", Action: ReadAction},
		{RoleName: roleName, Resource: "/studies/admin/*", Action: ReadAction},
		{RoleName: roleName, Resource: "/studies/admin/*", Action: WriteAction},
		{RoleName: roleName, Resource: "/projects/tre/*", Action: ReadAction},
		{RoleName: roleName, Resource: "/projects/dsh/*", Action: ReadAction},
		{RoleName: roleName, Resource: "/projects/sensitiveredcap/*", Action: ReadAction},
	}
}

func addIgOpsStaffPolicy(enforcer *casbin.SyncedEnforcer) {
	mustAddPolicies(enforcer, igPolicies(IGOpsStaff)...)
}

func addIgAdminPolicy(enforcer *casbin.SyncedEnforcer) {
	policies := append(igPolicies(IGAdmin),
		Policy{RoleName: IGAdmin, Resource: "/studies/*", Action: WriteAction},
		Policy{RoleName: IGAdmin, Resource: "/projects/tre/:id/pending-deletion", Action: WriteAction},
	)
	mustAddPolicies(enforcer, policies...)
}

func addDSHOpsStaffPolicy(enforcer *casbin.SyncedEnforcer) {
	mustAddPolicies(enforcer,
		Policy{RoleName: DSHOpsStaff, Resource: "/users", Action: ReadAction},
		Policy{RoleName: DSHOpsStaff, Resource: "/users/:id", Action: ReadAction},
		Policy{RoleName: DSHOpsStaff, Resource: "/tokens/dsh", Action: ReadAction},
		Policy{RoleName: DSHOpsStaff, Resource: "/tokens/dsh", Action: WriteAction},
		Policy{RoleName: DSHOpsStaff, Resource: "/tokens/dsh/*", Action: ReadAction},
		Policy{RoleName: DSHOpsStaff, Resource: "/tokens/dsh/*", Action: WriteAction},
		Policy{RoleName: DSHOpsStaff, Resource: "/studies", Action: ReadAction},
		Policy{RoleName: DSHOpsStaff, Resource: "/studies/:id", Action: ReadAction},
		Policy{RoleName: DSHOpsStaff, Resource: "/assets", Action: ReadAction},
		Policy{RoleName: DSHOpsStaff, Resource: "/contracts", Action: ReadAction},
		Policy{RoleName: DSHOpsStaff, Resource: "/projects", Action: ReadAction},
		Policy{RoleName: DSHOpsStaff, Resource: "/projects/dsh/*", Action: ReadAction},
	)
}

func mustAddPolicies(enforcer *casbin.SyncedEnforcer, policies ...Policy) {
	for _, policy := range policies {
		_ = must(addPolicy(enforcer, policy))
	}
}

func addPolicy(enforcer *casbin.SyncedEnforcer, policy Policy) (bool, error) {
	return enforcer.AddPolicy(string(policy.RoleName), policy.Resource, string(policy.Action))
}
