// Command fake-redcap serves the in-memory REDCap fake (internal/testutils/fakeredcap)
// over HTTP for the dev and e2e environments, which have no real REDCap.
//
// Environment:
//   - PORT: port to listen on (default 8080)
//   - FAKE_REDCAP_MODE: ok | error | timeout | export-fail (default ok)
//
// The only super token it accepts is fakeredcap.SuperToken.
package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/ucl-arc-tre/portal/internal/testutils/fakeredcap"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	fake := fakeredcap.NewFake()
	// Projects are kept in memory only. Start IDs from the current time so a
	// restart doesn't reuse IDs the Portal has already stored (they must be unique)
	fake.SetNextID(int(time.Now().Unix()))

	mode, err := fakeredcap.ParseMode(os.Getenv("FAKE_REDCAP_MODE"))
	if err != nil {
		slog.Error("Invalid mode", "mode", mode)
		os.Exit(1)
	}
	fake.SetMode(mode)

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           logRequests(fake),
		ReadHeaderTimeout: 10 * time.Second,
	}
	slog.Info("Starting fake REDCap", "addr", server.Addr)
	if err := server.ListenAndServe(); err != nil {
		slog.Error("Fake REDCap stopped", "error", err)
		os.Exit(1)
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// logRequests logs each request without its token or data values
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		_ = r.ParseForm() // cached on r, so the fake can still read the form
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		slog.Info("Fake REDCap request",
			"method", r.Method,
			"path", r.URL.Path,
			"content", r.PostForm.Get("content"),
			"status", recorder.status,
			"duration", time.Since(start),
		)
	})
}
