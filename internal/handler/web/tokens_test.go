package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/ucl-arc-tre/portal/internal/service/environments"
	"github.com/ucl-arc-tre/portal/internal/types"
)

func TestTokenEnvironment(t *testing.T) {
	for _, tc := range []struct {
		name        string
		environment string
		wantName    types.EnvironmentName
		wantScopes  []string
	}{
		{"tre", "tre", environments.TRE, []string{"tre:r", "tre:w"}},
		{"dsh", "dsh", environments.DSH, []string{"dsh:r", "dsh:w"}},
		{"redcap", "redcap", environments.SensitiveRedCap, []string{"redcap:r"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gotName, gotScopes, err := tokenEnvironment(tc.environment)
			require.NoError(t, err)
			assert.Equal(t, tc.wantName, gotName)
			assert.Equal(t, tc.wantScopes, gotScopes)
		})
	}

	_, _, err := tokenEnvironment("foo")
	assert.Error(t, err, "invalid environment should error")
}
