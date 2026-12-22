// Package server assembles the HTTP routes and runs the HTTP server.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"
)

const (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 60 * time.Second
	idleTimeout       = 2 * time.Minute
	// shutdownTimeout stays below the 10 s Docker waits before killing a container.
	shutdownTimeout = 8 * time.Second
)

// Routes holds what answers below each path.
type Routes struct {
	LocalRSS http.Handler // /rss/, protected by the secret of each address
	API      http.Handler // /api/
	Web      http.Handler // the rest
}

// NewHandler returns the routes of the server.
func NewHandler(version, publicURL string, routes Routes) (http.Handler, error) {
	mux := http.NewServeMux()
	mux.Handle("/rss/", routes.LocalRSS)
	mux.Handle("/api/", routes.API)
	mux.Handle("/", routes.Web)
	mux.HandleFunc("GET /healthz", handleHealthz(version))

	// Another website must not send forms or API calls in the name of the user.
	protection := http.NewCrossOriginProtection()
	if err := protection.AddTrustedOrigin(origin(publicURL)); err != nil {
		return nil, err
	}
	return compress(protection.Handler(mux)), nil
}

// origin keeps the scheme and the host of an address, already checked by the configuration.
func origin(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	return u.Scheme + "://" + u.Host
}

// handleHealthz tells that the process answers; it checks neither the database nor the downloads folder.
func handleHealthz(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// An error here means the client is gone: there is nobody left to tell.
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "version": version})
	}
}

// Serve answers requests on ln until ctx is cancelled, then lets running
// requests finish for at most shutdownTimeout.
func Serve(ctx context.Context, ln net.Listener, h http.Handler) error {
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		IdleTimeout:       idleTimeout,
		// No WriteTimeout: it would cut the streaming of long episodes.
	}

	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	// ctx is already cancelled, so the shutdown needs a context of its own.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	err := srv.Shutdown(shutdownCtx)
	if errors.Is(err, context.DeadlineExceeded) {
		return srv.Close() // a client still streaming must not block the shutdown
	}
	return err
}
