package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"main/internal/models"
	"main/internal/service"
	"main/internal/store"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeExerciseRepo struct {
	exercises []*models.AdminExercise
	err       error

	gotLimit    int
	gotExercise *models.AdminExercise
}

func (f *fakeExerciseRepo) SearchExercises(ctx context.Context, searchTerm string, limit int) ([]*models.Exercise, error) {
	return nil, nil
}
func (f *fakeExerciseRepo) GetExercises(ctx context.Context, limit int) ([]*models.AdminExercise, error) {
	f.gotLimit = limit
	return f.exercises, f.err
}
func (f *fakeExerciseRepo) GetAllExercises(ctx context.Context) ([]*models.AdminExercise, error) {
	return f.exercises, f.err
}
func (f *fakeExerciseRepo) CreateExercise(ctx context.Context, tx *sql.Tx, exercise *models.AdminExercise) (*models.AdminExercise, error) {
	f.gotExercise = exercise
	if f.err != nil {
		return nil, f.err
	}
	return exercise, nil
}
func (f *fakeExerciseRepo) AddExerciseAliases(ctx context.Context, tx *sql.Tx, aliases []string, exerciseId string) ([]string, error) {
	return aliases, f.err
}
func (f *fakeExerciseRepo) UpdateExercise(ctx context.Context, tx *sql.Tx, exercise *models.AdminExercise) (*models.AdminExercise, error) {
	f.gotExercise = exercise
	if f.err != nil {
		return nil, f.err
	}
	return exercise, nil
}
func (f *fakeExerciseRepo) UpdateExerciseAliases(ctx context.Context, tx *sql.Tx, aliases []string, exerciseId string) ([]string, error) {
	return aliases, f.err
}
func (f *fakeExerciseRepo) WithTx(ctx context.Context, fn func(*sql.Tx) error) error {
	return fn(nil)
}

func newAdminTestRouter(repo *fakeExerciseRepo) *chi.Mux {
	svc := service.NewExerciseService(repo)
	ah := NewAdminHandler(*svc)
	r := chi.NewRouter()
	r.Get("/admin/exercises", Handle(ah.GetExercises))
	r.Post("/admin/exercises", Handle(ah.CreateExercise))
	r.Put("/admin/exercises/{id}", Handle(ah.UpdateExercise))
	return r
}

func TestAdminHandlerGetExercises(t *testing.T) {
	t.Run("returns all exercises when limit is omitted", func(t *testing.T) {
		repo := &fakeExerciseRepo{
			exercises: []*models.AdminExercise{
				{ID: "barbell-bench-press", Name: "Barbell Bench Press", Equipment: "barbell", PrimaryMuscle: "chest", Aliases: []string{"bench press"}},
			},
		}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodGet, "/admin/exercises", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

		var got []*models.AdminExercise
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&got))
		require.Len(t, got, 1)
		assert.Equal(t, "barbell-bench-press", got[0].ID)
	})

	t.Run("passes valid limit query param", func(t *testing.T) {
		repo := &fakeExerciseRepo{exercises: []*models.AdminExercise{}}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodGet, "/admin/exercises?limit=10", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 10, repo.gotLimit)
	})

	t.Run("non-integer limit returns 400", func(t *testing.T) {
		repo := &fakeExerciseRepo{}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodGet, "/admin/exercises?limit=abc", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		var body struct {
			Code   string `json:"code"`
			Fields []struct {
				Field string `json:"field"`
			} `json:"fields"`
		}
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
		assert.Equal(t, "ERR_INVALID_REQUEST", body.Code)
		require.Len(t, body.Fields, 1)
		assert.Equal(t, "limit", body.Fields[0].Field)
	})

	t.Run("negative limit returns 400", func(t *testing.T) {
		repo := &fakeExerciseRepo{}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodGet, "/admin/exercises?limit=-5", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("store error returns 500", func(t *testing.T) {
		repo := &fakeExerciseRepo{err: errors.New("db down")}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodGet, "/admin/exercises", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestAdminHandlerCreateExercise(t *testing.T) {
	validJSON := `{"id":"cable-face-pull","name":"Cable Face Pull","equipment":"cable","primary_muscle":"rear_delts","secondary_muscles":["upper_back"],"steps":["Pull rope"],"aliases":["face pull"]}`

	t.Run("valid payload returns 201 and JSON exercise", func(t *testing.T) {
		repo := &fakeExerciseRepo{}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodPost, "/admin/exercises", strings.NewReader(validJSON))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

		var got models.AdminExercise
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&got))
		assert.Equal(t, "cable-face-pull", got.ID)
		assert.Equal(t, "Cable Face Pull", got.Name)
	})

	t.Run("malformed JSON returns 400", func(t *testing.T) {
		repo := &fakeExerciseRepo{}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodPost, "/admin/exercises", strings.NewReader(`{not-json`))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("null JSON body returns 400", func(t *testing.T) {
		repo := &fakeExerciseRepo{}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodPost, "/admin/exercises", strings.NewReader(`null`))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("validation failure returns 400 with fields", func(t *testing.T) {
		repo := &fakeExerciseRepo{}
		r := newAdminTestRouter(repo)

		bad := `{"id":"BAD SLUG","name":"X","equipment":"unknown","primary_muscle":"unknown"}`
		req := httptest.NewRequest(http.MethodPost, "/admin/exercises", strings.NewReader(bad))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("conflict error returns 409", func(t *testing.T) {
		repo := &fakeExerciseRepo{err: store.ErrExerciseIDConflict}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodPost, "/admin/exercises", strings.NewReader(validJSON))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusConflict, rec.Code)
	})
}

func TestAdminHandlerUpdateExercise(t *testing.T) {
	validJSON := `{"id":"body-id-should-be-ignored","name":"Cable Face Pull","equipment":"cable","primary_muscle":"rear_delts","secondary_muscles":["upper_back"],"steps":["Pull rope"],"aliases":["face pull"]}`

	t.Run("valid payload returns 200 and uses URL path id", func(t *testing.T) {
		repo := &fakeExerciseRepo{}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodPut, "/admin/exercises/cable-face-pull", strings.NewReader(validJSON))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		require.NotNil(t, repo.gotExercise)
		assert.Equal(t, "cable-face-pull", repo.gotExercise.ID)
	})

	t.Run("missing id param returns 400", func(t *testing.T) {
		repo := &fakeExerciseRepo{}
		svc := service.NewExerciseService(repo)
		h := Handle(NewAdminHandler(*svc).UpdateExercise)

		req := httptest.NewRequest(http.MethodPut, "/admin/exercises/", strings.NewReader(validJSON))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("malformed JSON returns 400", func(t *testing.T) {
		repo := &fakeExerciseRepo{}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodPut, "/admin/exercises/cable-face-pull", strings.NewReader(`{bad`))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("null JSON body returns 400", func(t *testing.T) {
		repo := &fakeExerciseRepo{}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodPut, "/admin/exercises/cable-face-pull", strings.NewReader(`null`))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("not found returns 404", func(t *testing.T) {
		repo := &fakeExerciseRepo{err: store.ErrNotFound}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodPut, "/admin/exercises/missing-id", strings.NewReader(validJSON))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("name conflict returns 409", func(t *testing.T) {
		repo := &fakeExerciseRepo{err: store.ErrExerciseNameConflict}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodPut, "/admin/exercises/cable-face-pull", strings.NewReader(validJSON))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusConflict, rec.Code)
	})

	t.Run("alias conflict returns 409", func(t *testing.T) {
		repo := &fakeExerciseRepo{err: store.ErrExerciseAliasesConflict}
		r := newAdminTestRouter(repo)

		req := httptest.NewRequest(http.MethodPut, "/admin/exercises/cable-face-pull", strings.NewReader(validJSON))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusConflict, rec.Code)
	})
}
