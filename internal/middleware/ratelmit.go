package middleware

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/httprate"
	"github.com/rs/zerolog/log"
	"github.com/ucl-arc-tre/portal/internal/config"
)

const (
	webRequestsPerMinute = 300
	// e2e tests make many requests in quick succession as the same user
	webRequestsPerMinuteTesting = 3000
)

// Create per-user rate limiting middleware. The default limit is raised in dev/testing
func NewWebRateLimit() gin.HandlerFunc {
	requestsPerMinute := webRequestsPerMinute
	if config.IsTesting() || config.IsDevDeploy() {
		log.Warn().Msg("Web rate limit raised in development + testing")
		requestsPerMinute = webRequestsPerMinuteTesting
	}
	defaultLimiter := httprate.NewRateLimiter(requestsPerMinute, time.Minute)
	slowLimiter := httprate.NewRateLimiter(5, time.Minute)
	slowPaths := config.RateLimitSlowPaths()

	handlerFunc := func(ctx *gin.Context) {
		onLimit := defaultLimiter.OnLimit
		if isSlow, exists := slowPaths[ctx.FullPath()]; exists && isSlow {
			onLimit = slowLimiter.OnLimit
		}

		key := ctx.GetHeader(usernameHeaderKey)
		if onLimit(ctx.Writer, ctx.Request, key) {
			ctx.AbortWithStatus(http.StatusTooManyRequests)
			return
		}
		ctx.Next()
	}

	return handlerFunc
}

func NewDefaultRateLimit() func(ctx *gin.Context) {
	limiter := httprate.NewRateLimiter(100, time.Minute)

	handlerFunc := func(ctx *gin.Context) {
		// This keys by the real IP. The application should always be
		// deployed behind a reverse proxy that sets the headers and
		// are, as so, not trivially spoofable
		key := ctx.ClientIP()
		if limiter.OnLimit(ctx.Writer, ctx.Request, key) {
			ctx.AbortWithStatus(http.StatusTooManyRequests)
			return
		}
		ctx.Next()
	}

	return handlerFunc
}
