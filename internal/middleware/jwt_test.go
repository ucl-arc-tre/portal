package middleware

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	apitre "github.com/ucl-arc-tre/portal/internal/openapi/tre"
	"github.com/ucl-arc-tre/portal/internal/service/tokens"
)

func TestExtractTokenFromHeader(t *testing.T) {
	invalidHeaders := []string{
		"",
		"Basic aGVsbG8gd29ybGQK",
		"Bearer a b",
		"Bearer ",
	}
	for _, tc := range invalidHeaders {
		t.Run(fmt.Sprintf("invalid [%s]", tc), func(t *testing.T) {
			_, err := extractTokenFromHeader(tc)
			assert.Error(t, err)
		})
	}

	value, err := extractTokenFromHeader("Bearer hello")
	assert.NoError(t, err)
	assert.Equal(t, "hello", value)
}

// Resolves raw tokens to claims without a database
type fakeClaimsParser map[string]tokens.Claims

func (p fakeClaimsParser) ParseClaims(rawToken string) (*tokens.Claims, error) {
	claims, ok := p[rawToken]
	if !ok {
		return nil, errors.New("unknown token")
	}
	return &claims, nil
}

// Only implements the endpoints used in the scope tests; others are rejected
// by the JWT middleware before reaching the handler
type stubTREServer struct {
	apitre.ServerInterface
}

func (stubTREServer) GetRedcapAccess(ctx *gin.Context) { ctx.JSON(http.StatusOK, []string{}) }
func (stubTREServer) GetProjects(ctx *gin.Context)     { ctx.JSON(http.StatusOK, []string{}) }

// Scopes are set per-operation by the generated TRE router from the OpenAPI spec
func TestJWTScopesEnforcedFromTRESpec(t *testing.T) {
	gin.SetMode(gin.TestMode)
	parser := fakeClaimsParser{
		"redcap": {Scopes: []string{"redcap:r"}},
		"tre":    {Scopes: []string{"tre:r", "tre:w"}},
	}
	router := gin.New()
	apitre.RegisterHandlersWithOptions(router, stubTREServer{}, apitre.GinServerOptions{
		Middlewares: []apitre.MiddlewareFunc{newJWT(parser)},
	})

	cases := []struct {
		name   string
		token  string
		path   string
		status int
	}{
		{"redcap token on redcap access", "redcap", "/redcap/access", http.StatusOK},
		{"redcap token on projects", "redcap", "/projects", http.StatusUnauthorized},
		{"tre token on redcap access", "tre", "/redcap/access", http.StatusUnauthorized},
		{"tre token on projects", "tre", "/projects", http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			assert.Equal(t, tc.status, rec.Code)
		})
	}
}
