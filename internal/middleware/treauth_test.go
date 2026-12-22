package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestTREAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accounts := gin.Accounts{"alice": "secret"} // pragma: allowlist secret

	// Stand-in for the JWT middleware, which needs a database: it marks the
	// request so the test can tell which authentication was chosen
	const jwtChosen = http.StatusTeapot
	jwt := func(ctx *gin.Context) { ctx.AbortWithStatus(jwtChosen) }
	auth := newTREAuth(gin.BasicAuth(accounts), jwt)

	for _, tc := range []struct {
		name       string
		scopes     []string
		basicAuth  bool
		wantStatus int // 0 when the request should pass
	}{
		{"tre:r route accepts basic auth", []string{"tre:r"}, true, 0},
		{"tre:w route accepts basic auth", []string{"tre:w"}, true, 0},
		{"tre:r route without credentials", []string{"tre:r"}, false, http.StatusUnauthorized},
		{"redcap:r route requires jwt", []string{"redcap:r"}, true, jwtChosen},
		{"mixed scopes require jwt", []string{"tre:r", "redcap:r"}, true, jwtChosen},
		{"no scopes require jwt", []string{}, true, jwtChosen},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.basicAuth {
				ctx.Request.SetBasicAuth("alice", "secret") // pragma: allowlist secret
			}
			ctx.Set(jwtScopesKey, tc.scopes)

			auth(ctx)

			if tc.wantStatus == 0 {
				assert.False(t, ctx.IsAborted())
			} else {
				assert.True(t, ctx.IsAborted())
				assert.Equal(t, tc.wantStatus, recorder.Code)
			}
		})
	}
}
