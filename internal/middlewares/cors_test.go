package middlewares

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseAllowedOrigins(t *testing.T) {
	t.Run("empty falls back to defaults", func(t *testing.T) {
		assert.Equal(t, DefaultAllowedOrigins, ParseAllowedOrigins(""))
		assert.Equal(t, DefaultAllowedOrigins, ParseAllowedOrigins(" ,  , "))
	})

	t.Run("trims spaces and trailing slashes", func(t *testing.T) {
		got := ParseAllowedOrigins(" https://kalorie.fit/ , http://localhost:3000/ , ")
		assert.Equal(t, []string{"https://kalorie.fit", "http://localhost:3000"}, got)
	})
}

func TestCORS(t *testing.T) {
	mw := CORS([]string{"https://kalorie.fit", "https://www.kalorie.fit"})

	t.Run("no Origin header passes straight through for mobile apps and webhooks", func(t *testing.T) {
		called := false
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodPost, "/v1/settings/sync", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assert.True(t, called)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
		assert.Contains(t, rec.Header().Values("Vary"), "Origin")
	})

	t.Run("allowed Origin receives CORS headers", func(t *testing.T) {
		called := false
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodPost, "/waitlist", nil)
		req.Header.Set("Origin", "https://kalorie.fit")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assert.True(t, called)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "https://kalorie.fit", rec.Header().Get("Access-Control-Allow-Origin"))
		assert.Equal(t, "GET, POST, PUT, DELETE, OPTIONS", rec.Header().Get("Access-Control-Allow-Methods"))
		assert.Equal(t, "Content-Type, Authorization", rec.Header().Get("Access-Control-Allow-Headers"))
		assert.Equal(t, "86400", rec.Header().Get("Access-Control-Max-Age"))
	})

	t.Run("allowed preflight returns 204 without invoking handler", func(t *testing.T) {
		called := false
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		}))

		req := httptest.NewRequest(http.MethodOptions, "/waitlist", nil)
		req.Header.Set("Origin", "https://www.kalorie.fit")
		req.Header.Set("Access-Control-Request-Method", "POST")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assert.False(t, called)
		assert.Equal(t, http.StatusNoContent, rec.Code)
		assert.Equal(t, "https://www.kalorie.fit", rec.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("disallowed Origin omits Access-Control-Allow-Origin on preflight and normal requests", func(t *testing.T) {
		called := false
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))

		preflight := httptest.NewRequest(http.MethodOptions, "/waitlist", nil)
		preflight.Header.Set("Origin", "https://evil.example.com")
		preflight.Header.Set("Access-Control-Request-Method", "POST")
		preflightRec := httptest.NewRecorder()
		handler.ServeHTTP(preflightRec, preflight)

		assert.False(t, called)
		assert.Equal(t, http.StatusNoContent, preflightRec.Code)
		assert.Empty(t, preflightRec.Header().Get("Access-Control-Allow-Origin"))

		req := httptest.NewRequest(http.MethodPost, "/waitlist", nil)
		req.Header.Set("Origin", "https://evil.example.com")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assert.True(t, called)
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
	})
}
