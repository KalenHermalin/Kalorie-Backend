package middlewares

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdminAuth(t *testing.T) {
	mw := AdminAuth([]byte("super-secret-password"))

	t.Run("missing Authorization header returns 401", func(t *testing.T) {
		called := false
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodGet, "/admin/exercises", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assert.False(t, called)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)

		var body map[string]any
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
		assert.Equal(t, "ERR_UNAUTHORIZED", body["code"])
	})

	malformedHeaders := []struct {
		name  string
		value string
	}{
		{"wrong scheme", "Basic super-secret-password"},
		{"missing token", "Bearer"},
		{"extra spaces", "Bearer super secret"},
		{"raw token without scheme", "super-secret-password"},
	}
	for _, tc := range malformedHeaders {
		t.Run("malformed header "+tc.name+" returns 400", func(t *testing.T) {
			called := false
			handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
			}))

			req := httptest.NewRequest(http.MethodGet, "/admin/exercises", nil)
			req.Header.Set("Authorization", tc.value)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			assert.False(t, called)
			assert.Equal(t, http.StatusBadRequest, rec.Code)

			var body map[string]any
			require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
			assert.Equal(t, "ERR_AUTH_HEADER_MALFORMED", body["code"])
		})
	}

	wrongPasswords := []struct {
		name  string
		token string
	}{
		{"different length", "wrong"},
		{"same length wrong chars", "super-secret-passworx"},
		{"case mismatch", "SUPER-SECRET-PASSWORD"},
	}
	for _, tc := range wrongPasswords {
		t.Run("wrong password "+tc.name+" returns 401", func(t *testing.T) {
			called := false
			handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
			}))

			req := httptest.NewRequest(http.MethodGet, "/admin/exercises", nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			assert.False(t, called)
			assert.Equal(t, http.StatusUnauthorized, rec.Code)

			var body map[string]any
			require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
			assert.Equal(t, "ERR_UNAUTHORIZED", body["code"])
		})
	}

	t.Run("valid password calls next handler", func(t *testing.T) {
		called := false
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodGet, "/admin/exercises", nil)
		req.Header.Set("Authorization", "Bearer super-secret-password")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assert.True(t, called)
		assert.Equal(t, http.StatusOK, rec.Code)
	})
}
