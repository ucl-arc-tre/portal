package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/web"
	"github.com/ucl-arc-tre/portal/internal/service/environments"
	"github.com/ucl-arc-tre/portal/internal/types"
)

func TestTokenEnvironment(t *testing.T) {
	for _, tc := range []struct {
		environment string
		wantName    types.EnvironmentName
	}{
		{"tre", environments.TRE},
		{"dsh", environments.DSH},
	} {
		t.Run(tc.environment, func(t *testing.T) {
			gotName, err := tokenEnvironment(tc.environment)
			require.NoError(t, err)
			assert.Equal(t, tc.wantName, gotName)
		})
	}

	for _, environment := range []string{"foo", "redcap"} {
		_, err := tokenEnvironment(environment)
		assert.Error(t, err, "invalid environment %q should error", environment)
	}
}

func TestTokenScopes(t *testing.T) {
	full, redcap, unknown := openapi.Full, openapi.Sensitiveredcap, openapi.TokenAccess("foo")

	for _, tc := range []struct {
		name            string
		environment     types.EnvironmentName
		access          *openapi.TokenAccess
		wantAccessLevel types.TokenAccessLevel
		wantScopes      []string
	}{
		{"tre default", environments.TRE, nil, types.TokenAccessFull, []string{"tre:r", "tre:w"}},
		{"tre full", environments.TRE, &full, types.TokenAccessFull, []string{"tre:r", "tre:w"}},
		{"tre redcap", environments.TRE, &redcap, types.TokenAccessSensitiveRedcap, []string{"sensitiveredcap:r"}},
		{"dsh default", environments.DSH, nil, types.TokenAccessFull, []string{"dsh:r", "dsh:w"}},
		{"dsh full", environments.DSH, &full, types.TokenAccessFull, []string{"dsh:r", "dsh:w"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gotAccess, err := tokenScopes(tc.environment, tc.access)
			require.NoError(t, err)
			assert.Equal(t, tc.wantAccessLevel, gotAccess.Level)
			assert.Equal(t, tc.wantScopes, []string(gotAccess.Scopes))
		})
	}

	for _, tc := range []struct {
		name        string
		environment types.EnvironmentName
		access      *openapi.TokenAccess
	}{
		{"dsh redcap", environments.DSH, &redcap},
		{"tre unknown access", environments.TRE, &unknown},
		{"unknown environment", environments.SensitiveRedCap, nil},
	} {
		t.Run(tc.name+" errors", func(t *testing.T) {
			_, err := tokenScopes(tc.environment, tc.access)
			assert.Error(t, err)
		})
	}
}
