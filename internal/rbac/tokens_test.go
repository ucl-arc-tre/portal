package rbac

import (
	"fmt"
	"testing"

	"github.com/casbin/casbin/v3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenPolicies(t *testing.T) {
	enforcer = must(casbin.NewSyncedEnforcer(makeCasbinModel()))
	addTreOpsStaffPolicy(enforcer)
	addDSHOpsStaffPolicy(enforcer)

	canManage := map[RoleName]map[string]bool{
		TreOpsStaff: {"tre": true, "dsh": false, "redcap": true},
		DSHOpsStaff: {"tre": false, "dsh": true, "redcap": false},
		Base:        {"tre": false, "dsh": false, "redcap": false},
	}
	operations := []struct {
		name   string
		path   func(env string) string
		action Action
	}{
		{"list", func(env string) string { return "/tokens/" + env }, ReadAction},
		{"create", func(env string) string { return "/tokens/" + env }, WriteAction},
		{"delete", func(env string) string { return fmt.Sprintf("/tokens/%s/%s", env, uuid.New()) }, WriteAction},
	}

	for role, envs := range canManage {
		user := makeUser(uuid.NewString())
		_, err := AddRole(user, role)
		require.NoError(t, err)

		t.Run(string(role), func(t *testing.T) {
			for env, want := range envs {
				t.Run(env, func(t *testing.T) {
					for _, op := range operations {
						got := must(enforcer.Enforce(user.ID.String(), op.path(env), string(op.action)))
						assert.Equal(t, want, got, "%s %s %s tokens", role, op.name, env)
					}
				})
			}
		})

	}
}
