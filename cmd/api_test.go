package main

import (
	"context"
	"main/internal/handlers"
	"main/internal/middlewares"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

type stubRemindStore struct {
	gotEmail string
}

func (s *stubRemindStore) Remind_user(ctx context.Context, email string) error {
	s.gotEmail = email
	return nil
}

func TestMountStaticRoutesRemovedAndCORSEnabled(t *testing.T) {
	remindStore := &stubRemindStore{}
	app := application{
		config: config{
			allowedOrigins: middlewares.DefaultAllowedOrigins,
		},
		systemHandler:   *handlers.NewSystemHander(),
		waitlistHandler: *handlers.NewWaitlistHandler(remindStore),
	}
	mux := app.mount()

	removedPaths := []string{
		"/",
		"/index.html",
		"/support",
		"/support.html",
		"/privacy",
		"/privacy.html",
		"/robots.txt",
		"/sitemap.xml",
		"/assets/site.css",
	}
	for _, path := range removedPaths {
		t.Run("static route removed "+path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusNotFound, rec.Code)
		})
	}

	t.Run("waitlist preflight allowed from kalorie.fit", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/waitlist", nil)
		req.Header.Set("Origin", "https://kalorie.fit")
		req.Header.Set("Access-Control-Request-Method", "POST")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNoContent, rec.Code)
		assert.Equal(t, "https://kalorie.fit", rec.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("waitlist POST succeeds from kalorie.fit", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/waitlist", strings.NewReader(`{"email":"user@kalorie.fit"}`))
		req.Header.Set("Origin", "https://kalorie.fit")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "https://kalorie.fit", rec.Header().Get("Access-Control-Allow-Origin"))
		assert.Equal(t, "user@kalorie.fit", remindStore.gotEmail)
	})

	t.Run("health check works without Origin for mobile app and monitors", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/system/health", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
	})
}
