package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/web"
	"github.com/ucl-arc-tre/portal/internal/service/environments"
)

func TestTokenEnvironmentAndScopes(t *testing.T) {
	name, scopes := tokenEnvironmentAndScopes(openapi.PostTokensEnvironmentParamsEnvironmentRedcap)
	assert.Equal(t, environments.SensitiveRedCap, name)
	assert.Equal(t, []string{"redcap:r"}, scopes)

	name, scopes = tokenEnvironmentAndScopes(openapi.PostTokensEnvironmentParamsEnvironmentTre)
	assert.Equal(t, environments.TRE, name)
	assert.Equal(t, []string{"tre:r", "tre:w"}, scopes)

	name, scopes = tokenEnvironmentAndScopes(openapi.PostTokensEnvironmentParamsEnvironmentDsh)
	assert.Equal(t, environments.DSH, name)
	assert.Equal(t, []string{"dsh:r", "dsh:w"}, scopes)
}
