package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"main/internal/handlers"
	"main/internal/middlewares"
	"main/internal/models"
	"main/internal/service"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubRemindStore struct {
	gotEmail string
}

func (s *stubRemindStore) Remind_user(ctx context.Context, email string) error {
	s.gotEmail = email
	return nil
}

type stubExerciseRepo struct {
	exercises []*models.AdminExercise
	created   *models.AdminExercise
	updated   *models.AdminExercise
}

func (s *stubExerciseRepo) SearchExercises(ctx context.Context, searchTerm string, limit int) ([]*models.Exercise, error) {
	return nil, nil
}
func (s *stubExerciseRepo) GetExercises(ctx context.Context, limit int) ([]*models.AdminExercise, error) {
	return s.exercises, nil
}
func (s *stubExerciseRepo) GetAllExercises(ctx context.Context) ([]*models.AdminExercise, error) {
	return s.exercises, nil
}
func (s *stubExerciseRepo) CreateExercise(ctx context.Context, tx *sql.Tx, exercise *models.AdminExercise) (*models.AdminExercise, error) {
	s.created = exercise
	return exercise, nil
}
func (s *stubExerciseRepo) AddExerciseAliases(ctx context.Context, tx *sql.Tx, aliases []string, exerciseId string) ([]string, error) {
	return aliases, nil
}
func (s *stubExerciseRepo) UpdateExercise(ctx context.Context, tx *sql.Tx, exercise *models.AdminExercise) (*models.AdminExercise, error) {
	s.updated = exercise
	return exercise, nil
}
func (s *stubExerciseRepo) UpdateExerciseAliases(ctx context.Context, tx *sql.Tx, aliases []string, exerciseId string) ([]string, error) {
	return aliases, nil
}
func (s *stubExerciseRepo) WithTx(ctx context.Context, fn func(*sql.Tx) error) error {
	return fn(nil)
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

func TestMountAdminRoutes(t *testing.T) {
	repo := &stubExerciseRepo{
		exercises: []*models.AdminExercise{
			{
				ID:            "barbell-bench-press",
				Name:          "Barbell Bench Press",
				Equipment:     "barbell",
				PrimaryMuscle: "chest",
				Aliases:       []string{"bench press"},
			},
		},
	}
	exSvc := service.NewExerciseService(repo)
	app := application{
		config: config{
			allowedOrigins: middlewares.DefaultAllowedOrigins,
			adminPassword:  []byte("test-secret"),
		},
		adminHandler: *handlers.NewAdminHandler(*exSvc),
	}
	mux := app.mount()

	t.Run("GET /admin redirects to /admin/", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusMovedPermanently, rec.Code)
		assert.Equal(t, "/admin/", rec.Header().Get("Location"))
	})

	t.Run("GET /admin/ serves embedded index.html with noindex and no-store", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "noindex, nofollow", rec.Header().Get("X-Robots-Tag"))
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		assert.Contains(t, rec.Body.String(), "Exercise Catalog Admin")
	})

	t.Run("GET /admin/admin.css and /admin/admin.js serve static assets", func(t *testing.T) {
		for _, path := range []string{"/admin/admin.css", "/admin/admin.js"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code, "path %s", path)
			assert.Equal(t, "noindex, nofollow", rec.Header().Get("X-Robots-Tag"))
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			assert.NotEmpty(t, rec.Body.String())
		}
	})

	t.Run("GET /admin/exercises rejects unauthenticated and wrong password", func(t *testing.T) {
		reqNoAuth := httptest.NewRequest(http.MethodGet, "/admin/exercises", nil)
		recNoAuth := httptest.NewRecorder()
		mux.ServeHTTP(recNoAuth, reqNoAuth)
		assert.Equal(t, http.StatusUnauthorized, recNoAuth.Code)

		reqWrong := httptest.NewRequest(http.MethodGet, "/admin/exercises", nil)
		reqWrong.Header.Set("Authorization", "Bearer nope")
		recWrong := httptest.NewRecorder()
		mux.ServeHTTP(recWrong, reqWrong)
		assert.Equal(t, http.StatusUnauthorized, recWrong.Code)
	})

	t.Run("GET /admin/exercises succeeds with valid admin password", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/exercises", nil)
		req.Header.Set("Authorization", "Bearer test-secret")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		var got []*models.AdminExercise
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&got))
		require.Len(t, got, 1)
		assert.Equal(t, "barbell-bench-press", got[0].ID)
	})

	t.Run("POST /admin/exercises creates exercise with 201", func(t *testing.T) {
		body := `{"id":"cable-face-pull","name":"Cable Face Pull","equipment":"cable","primary_muscle":"rear_delts","secondary_muscles":["upper_back"],"steps":["Pull rope to face"],"aliases":["face pull"]}`
		req := httptest.NewRequest(http.MethodPost, "/admin/exercises", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer test-secret")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		require.NotNil(t, repo.created)
		assert.Equal(t, "cable-face-pull", repo.created.ID)
	})

	t.Run("PUT /admin/exercises/{id} updates using URL id param", func(t *testing.T) {
		body := `{"id":"ignored-body-id","name":"Cable Face Pull Updated","equipment":"cable","primary_muscle":"rear_delts","secondary_muscles":["traps"],"steps":["Pull rope"],"aliases":["face pull"]}`
		req := httptest.NewRequest(http.MethodPut, "/admin/exercises/cable-face-pull", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer test-secret")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, repo.updated)
		assert.Equal(t, "cable-face-pull", repo.updated.ID)
		assert.Equal(t, "Cable Face Pull Updated", repo.updated.Name)
	})
}
