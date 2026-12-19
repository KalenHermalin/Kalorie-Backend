package service

import (
	"context"
	"database/sql"
	"errors"
	"main/internal/apperrors"
	"main/internal/models"
	"main/internal/store"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// MockExerciseRepo fakes the exercise store and records what the service passed to it.
type MockExerciseRepo struct {
	results      []*models.Exercise
	adminResults []*models.AdminExercise
	adminResult  *models.AdminExercise
	err          error
	txErr        error

	called        bool
	calledGetAll  bool
	calledGetLim  bool
	calledCreate  bool
	calledUpdate  bool
	calledWithTx  bool
	gotTerm       string
	gotLimit      int
	gotExercise   *models.AdminExercise
}

// SearchExercises implements [models.ExerciseRepository].
func (m *MockExerciseRepo) SearchExercises(ctx context.Context, searchTerm string, limit int) ([]*models.Exercise, error) {
	m.called = true
	m.gotTerm = searchTerm
	m.gotLimit = limit
	return m.results, m.err
}

func (m *MockExerciseRepo) GetExercises(ctx context.Context, limit int) ([]*models.AdminExercise, error) {
	m.called = true
	m.calledGetLim = true
	m.gotLimit = limit
	return m.adminResults, m.err
}

func (m *MockExerciseRepo) GetAllExercises(ctx context.Context) ([]*models.AdminExercise, error) {
	m.called = true
	m.calledGetAll = true
	return m.adminResults, m.err
}

func (m *MockExerciseRepo) CreateExercise(ctx context.Context, tx *sql.Tx, exercise *models.AdminExercise) (*models.AdminExercise, error) {
	m.called = true
	m.calledCreate = true
	m.gotExercise = exercise
	if m.err != nil {
		return nil, m.err
	}
	if m.adminResult != nil {
		return m.adminResult, nil
	}
	return exercise, nil
}

func (m *MockExerciseRepo) AddExerciseAliases(ctx context.Context, tx *sql.Tx, aliases []string, exerciseId string) ([]string, error) {
	return aliases, m.err
}

func (m *MockExerciseRepo) UpdateExercise(ctx context.Context, tx *sql.Tx, exercise *models.AdminExercise) (*models.AdminExercise, error) {
	m.called = true
	m.calledUpdate = true
	m.gotExercise = exercise
	if m.err != nil {
		return nil, m.err
	}
	if m.adminResult != nil {
		return m.adminResult, nil
	}
	return exercise, nil
}

func (m *MockExerciseRepo) UpdateExerciseAliases(ctx context.Context, tx *sql.Tx, aliases []string, exerciseId string) ([]string, error) {
	return aliases, m.err
}

func (m *MockExerciseRepo) WithTx(ctx context.Context, fn func(*sql.Tx) error) error {
	m.calledWithTx = true
	if m.txErr != nil {
		return m.txErr
	}
	return fn(nil)
}

func TestSearchExercisesPreparesTerm(t *testing.T) {
	tests := []struct {
		name     string
		term     string
		wantTerm string
	}{
		{"lowercases", "Bench Press", "bench press"},
		{"trims", "  rdl \t", "rdl"},
		{"escapes percent", "50%", `50\%`},
		{"escapes underscore", "a_b", `a\_b`},
		{"escapes backslash first", `a\b`, `a\\b`},
		{"two letter alias", "DL", "dl"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &MockExerciseRepo{results: []*models.Exercise{}}
			svc := NewExerciseService(repo)

			if _, err := svc.SearchExercises(context.Background(), tc.term, 20); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if repo.gotTerm != tc.wantTerm {
				t.Errorf("store got term %q, want %q", repo.gotTerm, tc.wantTerm)
			}
		})
	}
}

func TestSearchExercisesLimit(t *testing.T) {
	tests := []struct {
		name      string
		limit     int
		wantLimit int
	}{
		{"passes through", 20, 20},
		{"one", 1, 1},
		{"at cap", 50, 50},
		{"capped", 500, 50},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &MockExerciseRepo{results: []*models.Exercise{}}
			svc := NewExerciseService(repo)

			if _, err := svc.SearchExercises(context.Background(), "bench", tc.limit); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if repo.gotLimit != tc.wantLimit {
				t.Errorf("store got limit %d, want %d", repo.gotLimit, tc.wantLimit)
			}
		})
	}
}

func TestSearchExercisesBadRequest(t *testing.T) {
	tests := []struct {
		name      string
		term      string
		limit     int
		wantField string
	}{
		{"empty query", "", 20, "q"},
		{"one character", "a", 20, "q"},
		{"only whitespace", "     ", 20, "q"},
		{"one character after trimming", "  a  ", 20, "q"},
		{"too long", strings.Repeat("a", 51), 20, "q"},
		{"too long in characters, not bytes", strings.Repeat("é", 51), 20, "q"},
		{"negative limit", "bench", -1, "limit"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &MockExerciseRepo{}
			svc := NewExerciseService(repo)

			results, err := svc.SearchExercises(context.Background(), tc.term, tc.limit)
			if !apperrors.Is(err, apperrors.BadRequest) {
				t.Fatalf("expected BadRequest, got %v", err)
			}
			var kerr *apperrors.KError
			errors.As(err, &kerr)
			if len(kerr.Fields) != 1 || kerr.Fields[0].Field != tc.wantField {
				t.Errorf("expected one field error on %q, got %+v", tc.wantField, kerr.Fields)
			}
			if results != nil {
				t.Errorf("expected nil results, got %v", results)
			}
			if repo.called {
				t.Error("store should not be called for an invalid request")
			}
		})
	}
}

func TestSearchExercisesMultibyteWithinLimits(t *testing.T) {
	// 50 two-byte characters is 100 bytes but still within the 50 character limit.
	repo := &MockExerciseRepo{results: []*models.Exercise{}}
	svc := NewExerciseService(repo)

	if _, err := svc.SearchExercises(context.Background(), strings.Repeat("é", 50), 20); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := svc.SearchExercises(context.Background(), "éé", 20); err != nil {
		t.Fatalf("two multibyte characters should be long enough, got: %v", err)
	}
}

func TestSearchExercisesReturnsResults(t *testing.T) {
	want := []*models.Exercise{{ID: "romanian-deadlift"}, {ID: "dumbbell-romanian-deadlift"}}
	repo := &MockExerciseRepo{results: want}
	svc := NewExerciseService(repo)

	got, err := svc.SearchExercises(context.Background(), "rdl", 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("expected the store's results unchanged, got %v", got)
	}
}

func TestSearchExercisesStoreError(t *testing.T) {
	storeErr := errors.New("connection refused")
	repo := &MockExerciseRepo{err: storeErr}
	svc := NewExerciseService(repo)

	results, err := svc.SearchExercises(context.Background(), "bench", 20)
	if !errors.Is(err, storeErr) {
		t.Fatalf("expected the store error to be passed up, got %v", err)
	}
	var kerr *apperrors.KError
	if errors.As(err, &kerr) {
		t.Errorf("store errors should not get a kind (Handle turns them into Internal), got %v", kerr.Kind.Code)
	}
	if results != nil {
		t.Errorf("expected nil results, got %v", results)
	}
}

// --- Admin Exercise Service Tests ---

func validAdminExercise() *models.AdminExercise {
	return &models.AdminExercise{
		ID:               "cable-face-pull",
		Name:             "Cable Face Pull",
		Equipment:        "cable",
		PrimaryMuscle:    "rear_delts",
		SecondaryMuscles: []string{"upper_back", "traps"},
		Steps:            []string{"Attach rope at eye level.", "Pull rope toward face."},
		Aliases:          []string{"face pull", "rope face pull"},
	}
}

func TestGetExercises(t *testing.T) {
	t.Run("zero limit calls GetAllExercises", func(t *testing.T) {
		want := []*models.AdminExercise{validAdminExercise()}
		repo := &MockExerciseRepo{adminResults: want}
		svc := NewExerciseService(repo)

		got, err := svc.GetExercises(context.Background(), 0)
		require.NoError(t, err)
		assert.True(t, repo.calledGetAll)
		assert.False(t, repo.calledGetLim)
		assert.Equal(t, want, got)
	})

	t.Run("positive limit calls GetExercises and caps at 50", func(t *testing.T) {
		tests := []struct {
			name      string
			limit     int
			wantLimit int
		}{
			{"within cap", 15, 15},
			{"at cap", 50, 50},
			{"above cap", 200, 50},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				repo := &MockExerciseRepo{adminResults: []*models.AdminExercise{}}
				svc := NewExerciseService(repo)

				_, err := svc.GetExercises(context.Background(), tc.limit)
				require.NoError(t, err)
				assert.True(t, repo.calledGetLim)
				assert.False(t, repo.calledGetAll)
				assert.Equal(t, tc.wantLimit, repo.gotLimit)
			})
		}
	})

	t.Run("negative limit returns BadRequest without calling store", func(t *testing.T) {
		repo := &MockExerciseRepo{}
		svc := NewExerciseService(repo)

		got, err := svc.GetExercises(context.Background(), -5)
		assert.Nil(t, got)
		assert.False(t, repo.called)
		assert.True(t, apperrors.Is(err, apperrors.BadRequest))

		var kerr *apperrors.KError
		require.ErrorAs(t, err, &kerr)
		require.Len(t, kerr.Fields, 1)
		assert.Equal(t, "limit", kerr.Fields[0].Field)
	})

	t.Run("store error propagates unwrapped", func(t *testing.T) {
		storeErr := errors.New("db unreachable")
		repo := &MockExerciseRepo{err: storeErr}
		svc := NewExerciseService(repo)

		got, err := svc.GetExercises(context.Background(), 0)
		assert.Nil(t, got)
		assert.ErrorIs(t, err, storeErr)
		var kerr *apperrors.KError
		assert.False(t, errors.As(err, &kerr))
	})
}

func TestCreateExerciseNormalizesAndSucceeds(t *testing.T) {
	repo := &MockExerciseRepo{}
	svc := NewExerciseService(repo)

	input := &models.AdminExercise{
		ID:               "  Cable-Face-Pull  ",
		Name:             "  Cable Face Pull  ",
		Equipment:        "  CABLE ",
		PrimaryMuscle:    "  Rear_Delts ",
		SecondaryMuscles: nil,
		Steps:            []string{"  Attach rope.  ", "", "   ", "Pull back.  "},
		Aliases:          []string{"  Face Pull ", "face pull", "", "  ROPE PULL  "},
	}

	got, err := svc.CreateExercise(context.Background(), input)
	require.NoError(t, err)
	assert.True(t, repo.calledWithTx)
	assert.True(t, repo.calledCreate)
	require.NotNil(t, repo.gotExercise)

	assert.Equal(t, "cable-face-pull", repo.gotExercise.ID)
	assert.Equal(t, "Cable Face Pull", repo.gotExercise.Name)
	assert.Equal(t, "cable", repo.gotExercise.Equipment)
	assert.Equal(t, "rear_delts", repo.gotExercise.PrimaryMuscle)
	assert.Equal(t, []string{}, repo.gotExercise.SecondaryMuscles)
	assert.Equal(t, []string{"Attach rope.", "Pull back."}, repo.gotExercise.Steps)
	assert.Equal(t, []string{"face pull", "rope pull"}, repo.gotExercise.Aliases)
	assert.Equal(t, repo.gotExercise, got)
}

func TestCreateExerciseValidationErrors(t *testing.T) {
	tests := []struct {
		name      string
		mutate    func(e *models.AdminExercise)
		wantField string
	}{
		{"empty id", func(e *models.AdminExercise) { e.ID = "" }, "id"},
		{"invalid slug characters", func(e *models.AdminExercise) { e.ID = "bad_slug!" }, "id"},
		{"double hyphen slug", func(e *models.AdminExercise) { e.ID = "bad--slug" }, "id"},
		{"id too long", func(e *models.AdminExercise) { e.ID = strings.Repeat("a", 101) }, "id"},
		{"name too short", func(e *models.AdminExercise) { e.Name = "A" }, "name"},
		{"name too long", func(e *models.AdminExercise) { e.Name = strings.Repeat("a", 101) }, "name"},
		{"invalid equipment", func(e *models.AdminExercise) { e.Equipment = "laser" }, "equipment"},
		{"invalid primary muscle", func(e *models.AdminExercise) { e.PrimaryMuscle = "wings" }, "primary_muscle"},
		{"invalid secondary muscle", func(e *models.AdminExercise) { e.SecondaryMuscles = []string{"wings"} }, "secondary_muscles"},
		{"secondary includes primary", func(e *models.AdminExercise) { e.SecondaryMuscles = []string{"rear_delts"} }, "secondary_muscles"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &MockExerciseRepo{}
			svc := NewExerciseService(repo)
			input := validAdminExercise()
			tc.mutate(input)

			got, err := svc.CreateExercise(context.Background(), input)
			assert.Nil(t, got)
			assert.False(t, repo.calledWithTx, "store transaction should not start on invalid input")
			assert.True(t, apperrors.Is(err, apperrors.BadRequest))

			var kerr *apperrors.KError
			require.ErrorAs(t, err, &kerr)
			require.Len(t, kerr.Fields, 1)
			assert.Equal(t, tc.wantField, kerr.Fields[0].Field)
		})
	}
}

func TestCreateExerciseStoreErrorMapping(t *testing.T) {
	t.Run("ID conflict maps to ExerciseConflict on id", func(t *testing.T) {
		repo := &MockExerciseRepo{err: store.ErrExerciseIDConflict}
		svc := NewExerciseService(repo)

		got, err := svc.CreateExercise(context.Background(), validAdminExercise())
		assert.Nil(t, got)
		assert.True(t, apperrors.Is(err, apperrors.ExerciseConflict))
		var kerr *apperrors.KError
		require.ErrorAs(t, err, &kerr)
		require.Len(t, kerr.Fields, 1)
		assert.Equal(t, "id", kerr.Fields[0].Field)
	})

	t.Run("name conflict maps to ExerciseConflict on name", func(t *testing.T) {
		repo := &MockExerciseRepo{err: store.ErrExerciseNameConflict}
		svc := NewExerciseService(repo)

		got, err := svc.CreateExercise(context.Background(), validAdminExercise())
		assert.Nil(t, got)
		assert.True(t, apperrors.Is(err, apperrors.ExerciseConflict))
		var kerr *apperrors.KError
		require.ErrorAs(t, err, &kerr)
		require.Len(t, kerr.Fields, 1)
		assert.Equal(t, "name", kerr.Fields[0].Field)
	})

	t.Run("alias conflict maps to ExerciseConflict on aliases", func(t *testing.T) {
		repo := &MockExerciseRepo{err: store.ErrExerciseAliasesConflict}
		svc := NewExerciseService(repo)

		got, err := svc.CreateExercise(context.Background(), validAdminExercise())
		assert.Nil(t, got)
		assert.True(t, apperrors.Is(err, apperrors.ExerciseConflict))
		var kerr *apperrors.KError
		require.ErrorAs(t, err, &kerr)
		require.Len(t, kerr.Fields, 1)
		assert.Equal(t, "aliases", kerr.Fields[0].Field)
	})

	t.Run("unexpected store error propagates unwrapped", func(t *testing.T) {
		boom := errors.New("connection reset")
		repo := &MockExerciseRepo{err: boom}
		svc := NewExerciseService(repo)

		got, err := svc.CreateExercise(context.Background(), validAdminExercise())
		assert.Nil(t, got)
		assert.ErrorIs(t, err, boom)
		var kerr *apperrors.KError
		assert.False(t, errors.As(err, &kerr))
	})
}

func TestUpdateExercise(t *testing.T) {
	t.Run("normalizes and updates inside transaction", func(t *testing.T) {
		repo := &MockExerciseRepo{}
		svc := NewExerciseService(repo)

		input := validAdminExercise()
		input.Name = "  Updated Face Pull  "
		input.Aliases = []string{"  Face Pull ", "FACE PULL"}

		got, err := svc.UpdateExercise(context.Background(), input)
		require.NoError(t, err)
		assert.True(t, repo.calledWithTx)
		assert.True(t, repo.calledUpdate)
		assert.Equal(t, "Updated Face Pull", got.Name)
		assert.Equal(t, []string{"face pull"}, got.Aliases)
	})

	t.Run("invalid input returns BadRequest without starting tx", func(t *testing.T) {
		repo := &MockExerciseRepo{}
		svc := NewExerciseService(repo)
		input := validAdminExercise()
		input.Equipment = "not_real"

		got, err := svc.UpdateExercise(context.Background(), input)
		assert.Nil(t, got)
		assert.False(t, repo.calledWithTx)
		assert.True(t, apperrors.Is(err, apperrors.BadRequest))
	})

	t.Run("not found maps to apperrors.NotFound", func(t *testing.T) {
		repo := &MockExerciseRepo{err: store.ErrNotFound}
		svc := NewExerciseService(repo)

		got, err := svc.UpdateExercise(context.Background(), validAdminExercise())
		assert.Nil(t, got)
		assert.True(t, apperrors.Is(err, apperrors.NotFound))
	})

	t.Run("name conflict maps to ExerciseConflict on name", func(t *testing.T) {
		repo := &MockExerciseRepo{err: store.ErrExerciseNameConflict}
		svc := NewExerciseService(repo)

		got, err := svc.UpdateExercise(context.Background(), validAdminExercise())
		assert.Nil(t, got)
		assert.True(t, apperrors.Is(err, apperrors.ExerciseConflict))
		var kerr *apperrors.KError
		require.ErrorAs(t, err, &kerr)
		require.Len(t, kerr.Fields, 1)
		assert.Equal(t, "name", kerr.Fields[0].Field)
	})

	t.Run("alias conflict maps to ExerciseConflict on aliases", func(t *testing.T) {
		repo := &MockExerciseRepo{err: store.ErrExerciseAliasesConflict}
		svc := NewExerciseService(repo)

		got, err := svc.UpdateExercise(context.Background(), validAdminExercise())
		assert.Nil(t, got)
		assert.True(t, apperrors.Is(err, apperrors.ExerciseConflict))
		var kerr *apperrors.KError
		require.ErrorAs(t, err, &kerr)
		require.Len(t, kerr.Fields, 1)
		assert.Equal(t, "aliases", kerr.Fields[0].Field)
	})

	t.Run("unexpected error propagates unwrapped", func(t *testing.T) {
		boom := errors.New("tx failed")
		repo := &MockExerciseRepo{txErr: boom}
		svc := NewExerciseService(repo)

		got, err := svc.UpdateExercise(context.Background(), validAdminExercise())
		assert.Nil(t, got)
		assert.ErrorIs(t, err, boom)
		var kerr *apperrors.KError
		assert.False(t, errors.As(err, &kerr))
	})
}
