// Package server exposes the ZPL render and lint HTTP API.
package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/eduardomedina230/zplstudio/internal/version"
)

// Server is the HTTP API and the embedded preview page.
type Server struct {
	cfg     Config
	log     *slog.Logger
	version string
	handler http.Handler
	slots   chan struct{} // one token per render allowed to run at once
}

// New builds a server. A nil logger discards logs.
func New(cfg Config, logger *slog.Logger) *Server {
	cfg = cfg.normalized()
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, &slog.HandlerOptions{Level: slog.Level(1000)}))
	}
	s := &Server{cfg: cfg, log: logger, version: version.Version, slots: make(chan struct{}, cfg.MaxConcurrency)}
	s.handler = withMiddleware(logger, cfg, s.routes())
	return s
}

// Handler is the fully wrapped HTTP handler, useful for tests.
func (s *Server) Handler() http.Handler { return s.handler }

// Run listens until ctx is canceled, then shuts down gracefully.
func (s *Server) Run(ctx context.Context) error {
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", s.cfg.Port),
		Handler:           s.handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       s.cfg.Timeout + 10*time.Second,
		WriteTimeout:      s.cfg.Timeout + 30*time.Second,
		IdleTimeout:       time.Minute,
	}
	errCh := make(chan error, 1)
	go func() {
		err := srv.ListenAndServe()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
	}()
	select {
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), s.cfg.Timeout)
		defer cancel()
		_ = srv.Shutdown(shut)
		return <-errCh
	case err := <-errCh:
		return err
	}
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /version", s.handleVersion)
	mux.HandleFunc("POST /v1/render", s.handleRender)
	mux.HandleFunc("POST /v1/lint", s.handleLint)
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /app.js", s.handleAsset("app.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /style.css", s.handleAsset("style.css", "text/css; charset=utf-8"))
	return mux
}
