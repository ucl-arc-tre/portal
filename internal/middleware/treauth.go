package middleware

import (
	"slices"

	"github.com/gin-gonic/gin"
)

// legacyBasicAuthScopes are the scopes that legacy TRE Basic Auth accounts
// implicitly hold. Routes requiring any other scope always need a JWT.
var legacyBasicAuthScopes = []string{"tre:r", "tre:w"}

// NewTREAuth authenticates TRE API requests. Without Basic Auth accounts every
// route requires a JWT. With them, routes whose required scopes are all legacy
// TRE scopes accept Basic Auth, and all others still require a JWT so that
// their scope is enforced.
func NewTREAuth(basicAuthAccounts gin.Accounts) func(*gin.Context) {
	if len(basicAuthAccounts) == 0 {
		return NewJWT()
	}
	return newTREAuth(gin.BasicAuth(basicAuthAccounts), NewJWT())
}

func newTREAuth(basicAuth func(*gin.Context), jwt func(*gin.Context)) func(*gin.Context) {
	return func(ctx *gin.Context) {
		requiredScopes := ctx.MustGet(jwtScopesKey).([]string) // Set by openapi
		if allowsBasicAuth(requiredScopes) {
			basicAuth(ctx)
		} else {
			jwt(ctx)
		}
	}
}

func allowsBasicAuth(requiredScopes []string) bool {
	if len(requiredScopes) == 0 {
		return false
	}
	for _, scope := range requiredScopes {
		if !slices.Contains(legacyBasicAuthScopes, scope) {
			return false
		}
	}
	return true
}
