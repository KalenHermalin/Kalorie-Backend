package store

import (
	"context"
	"database/sql"
	"main/internal/models"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These tests run against the seeded catalog (migrations/..._seed_exercises.sql).
// clearTables only truncates users, so the seed survives between tests.
// Search terms are passed the way the service hands them over: trimmed, lowercased and LIKE-escaped.

func searchIDs(t *testing.T, term string, limit int) []string {
	t.Helper()
	exerciseStore := NewPostgressExerciseStore(testDB)
	results, err := exerciseStore.SearchExercises(context.Background(), term, limit)
	require.NoError(t, err)
	ids := make([]string, len(results))
	for i, e := range results {
		ids[i] = e.ID
	}
	return ids
}

func TestExerciseSeedLoaded(t *testing.T) {
	var exercises, aliases int
	require.NoError(t, testDB.QueryRow(`SELECT count(*) FROM exercises`).Scan(&exercises))
	require.NoError(t, testDB.QueryRow(`SELECT count(*) FROM exercise_aliases`).Scan(&aliases))
	assert.Equal(t, 198, exercises)
	assert.Equal(t, 480, aliases)
}

func TestSearchExercisesRanking(t *testing.T) {
	tests := []struct {
		name    string
		term    string
		firstID string
	}{
		{"exact name", "barbell bench press", "barbell-bench-press"},
		{"exact alias", "rdl", "romanian-deadlift"},
		{"exact alias beats other names containing it", "bench press", "barbell-bench-press"},
		{"exact alias shorter than three letters", "dl", "barbell-deadlift"},
		{"exact alias beats prefix matches", "squat", "barbell-back-squat"},
		{"alias prefix", "deadl", "barbell-deadlift"},
		{"alias without space", "skullcrusher", "skull-crusher"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ids := searchIDs(t, tc.term, 20)
			require.NotEmpty(t, ids)
			assert.Equal(t, tc.firstID, ids[0], "results: %v", ids)
		})
	}
}

// Typos are matched by `<%`, which the store runs with pg_trgm.word_similarity_threshold = 0.5.
func TestSearchExercisesTypo(t *testing.T) {
	tests := []struct {
		name   string
		term   string
		wantID string
	}{
		{"missing letter in a short word", "dedlift", "barbell-deadlift"},
		{"missing space", "legpress", "leg-press"},
		{"missing letter", "skul crusher", "skull-crusher"},
		{"swapped letters", "romanain deadlift", "romanian-deadlift"},
		{"extra letter", "squaat", "barbell-back-squat"},
		{"truncated", "bench pres", "barbell-bench-press"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ids := searchIDs(t, tc.term, 20)
			assert.Contains(t, ids, tc.wantID)
		})
	}
}

func TestSearchExercisesLooseMatchesRankLast(t *testing.T) {
	// The 0.5 threshold lets weaker matches in (e.g. "lateral raise" for "calf raise"); they must sort after the real ones.
	ids := searchIDs(t, "calf raise", 20)
	require.GreaterOrEqual(t, len(ids), 4)
	assert.ElementsMatch(t,
		[]string{"standing-calf-raise", "leg-press-calf-raise", "seated-calf-raise", "smith-machine-calf-raise"},
		ids[:4], "results: %v", ids)
}

func TestSearchExercisesThresholdDoesNotLeak(t *testing.T) {
	// SET LOCAL must end with the search's transaction, not stay on the pooled connection.
	exerciseStore := NewPostgressExerciseStore(testDB)
	testDB.SetMaxOpenConns(1)
	t.Cleanup(func() { testDB.SetMaxOpenConns(0) })

	_, err := exerciseStore.SearchExercises(context.Background(), "dedlift", 20)
	require.NoError(t, err)

	var threshold string
	require.NoError(t, testDB.QueryRow(`SHOW pg_trgm.word_similarity_threshold`).Scan(&threshold))
	assert.Equal(t, "0.6", threshold)
}

func TestSearchExercisesGroupsAliasMatches(t *testing.T) {
	// "rdl" matches several aliases of the same exercises; each exercise must appear once.
	ids := searchIDs(t, "rdl", 50)
	seen := map[string]bool{}
	for _, id := range ids {
		assert.False(t, seen[id], "duplicate exercise %s in %v", id, ids)
		seen[id] = true
	}
	assert.Contains(t, ids, "dumbbell-romanian-deadlift")
	assert.Contains(t, ids, "single-leg-romanian-deadlift")
}

func TestSearchExercisesNoResults(t *testing.T) {
	exerciseStore := NewPostgressExerciseStore(testDB)
	results, err := exerciseStore.SearchExercises(context.Background(), "xyzq", 20)
	require.NoError(t, err)
	assert.NotNil(t, results, "no results must be an empty slice so it encodes as []")
	assert.Empty(t, results)
}

func TestSearchExercisesEscapedWildcards(t *testing.T) {
	// The service escapes % and _ so they match literally; no exercise name contains them.
	assert.Empty(t, searchIDs(t, `\%`, 20))
	assert.Empty(t, searchIDs(t, `\_\_`, 20))
}

func TestSearchExercisesLimit(t *testing.T) {
	ids := searchIDs(t, "squat", 3)
	assert.Len(t, ids, 3)
	assert.Equal(t, "barbell-back-squat", ids[0])
}

func TestSearchExercisesFewerMatchesThanLimit(t *testing.T) {
	ids := searchIDs(t, "zercher", 50)
	assert.Equal(t, []string{"zercher-squat"}, ids)
}

func TestSearchExercisesNameAndAliasMatchSameExercise(t *testing.T) {
	// "skull crusher" is the name of one exercise and an alias of the same one; it must appear once, first.
	ids := searchIDs(t, "skull crusher", 50)
	require.NotEmpty(t, ids)
	assert.Equal(t, "skull-crusher", ids[0])
	count := 0
	for _, id := range ids {
		if id == "skull-crusher" {
			count++
		}
	}
	assert.Equal(t, 1, count)
}

func TestSearchExercisesCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	results, err := NewPostgressExerciseStore(testDB).SearchExercises(ctx, "bench", 20)
	assert.Error(t, err)
	assert.Nil(t, results)
}

func TestSearchExercisesSkipsDeleted(t *testing.T) {
	_, err := testDB.Exec(`UPDATE exercises SET deleted_at = now() WHERE id = 'romanian-deadlift'`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := testDB.Exec(`UPDATE exercises SET deleted_at = NULL WHERE id = 'romanian-deadlift'`)
		require.NoError(t, err)
	})

	ids := searchIDs(t, "rdl", 50)
	assert.NotContains(t, ids, "romanian-deadlift")
}

func TestSearchExercisesScansAllFields(t *testing.T) {
	exerciseStore := NewPostgressExerciseStore(testDB)
	results, err := exerciseStore.SearchExercises(context.Background(), "barbell bench press", 1)
	require.NoError(t, err)
	require.Len(t, results, 1)

	e := results[0]
	assert.Equal(t, "barbell-bench-press", e.ID)
	assert.Equal(t, "Barbell Bench Press", e.Name)
	assert.Equal(t, "barbell", e.Equipment)
	assert.Equal(t, "chest", e.PrimaryMuscle)
	assert.NotEmpty(t, e.SecondaryMuscles)
	assert.NotEmpty(t, e.Steps)
	assert.False(t, e.CreatedAt.IsZero())
	assert.False(t, e.UpdatedAt.IsZero())
}

// --- Admin Exercise Store Integration Tests ---

func cleanupExercise(t *testing.T, id string) {
	t.Helper()
	t.Cleanup(func() {
		_, err := testDB.Exec(`DELETE FROM exercises WHERE id = $1`, id)
		require.NoError(t, err)
	})
}

func TestGetAllExercises(t *testing.T) {
	exerciseStore := NewPostgressExerciseStore(testDB)
	all, err := exerciseStore.GetAllExercises(context.Background())
	require.NoError(t, err)
	assert.Len(t, all, 198)

	// Verify ordering matches Postgres's ORDER BY name (independent of DB locale collation).
	rows, err := testDB.Query(`SELECT id FROM exercises WHERE deleted_at IS NULL ORDER BY name`)
	require.NoError(t, err)
	defer rows.Close()
	var wantIDs []string
	for rows.Next() {
		var id string
		require.NoError(t, rows.Scan(&id))
		wantIDs = append(wantIDs, id)
	}
	require.NoError(t, rows.Err())

	gotIDs := make([]string, len(all))
	for i, ex := range all {
		gotIDs[i] = ex.ID
	}
	assert.Equal(t, wantIDs, gotIDs)

	var rdl *models.AdminExercise
	for _, ex := range all {
		if ex.ID == "romanian-deadlift" {
			rdl = ex
			break
		}
	}
	require.NotNil(t, rdl)
	assert.Contains(t, rdl.Aliases, "rdl")
}

func TestGetAllExercisesSkipsDeleted(t *testing.T) {
	_, err := testDB.Exec(`UPDATE exercises SET deleted_at = now() WHERE id = 'romanian-deadlift'`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := testDB.Exec(`UPDATE exercises SET deleted_at = NULL WHERE id = 'romanian-deadlift'`)
		require.NoError(t, err)
	})

	exerciseStore := NewPostgressExerciseStore(testDB)
	all, err := exerciseStore.GetAllExercises(context.Background())
	require.NoError(t, err)
	assert.Len(t, all, 197)
	for _, ex := range all {
		assert.NotEqual(t, "romanian-deadlift", ex.ID)
	}
}

func TestGetExercisesWithLimit(t *testing.T) {
	exerciseStore := NewPostgressExerciseStore(testDB)
	all, err := exerciseStore.GetAllExercises(context.Background())
	require.NoError(t, err)

	results, err := exerciseStore.GetExercises(context.Background(), 5)
	require.NoError(t, err)
	require.Len(t, results, 5)
	for i := range results {
		assert.Equal(t, all[i].ID, results[i].ID)
	}
}

func TestCreateExerciseWithAliases(t *testing.T) {
	exerciseStore := NewPostgressExerciseStore(testDB)
	id := "test-landmine-press"
	cleanupExercise(t, id)

	input := &models.AdminExercise{
		ID:               id,
		Name:             "Test Landmine Press",
		Equipment:        "barbell",
		PrimaryMuscle:    "front_delts",
		SecondaryMuscles: []string{"triceps", "abs"},
		Steps:            []string{"Hold the barbell sleeve at shoulder height.", "Press upward and forward."},
		Aliases:          []string{"test half kneeling press", "test one arm landmine"},
	}

	var created *models.AdminExercise
	err := exerciseStore.WithTx(context.Background(), func(tx *sql.Tx) error {
		var txErr error
		created, txErr = exerciseStore.CreateExercise(context.Background(), tx, input)
		return txErr
	})
	require.NoError(t, err)
	require.NotNil(t, created)

	assert.Equal(t, id, created.ID)
	assert.Equal(t, "Test Landmine Press", created.Name)
	assert.Equal(t, "barbell", created.Equipment)
	assert.Equal(t, "front_delts", created.PrimaryMuscle)
	assert.Equal(t, []string{"triceps", "abs"}, created.SecondaryMuscles)
	assert.Equal(t, []string{"Hold the barbell sleeve at shoulder height.", "Press upward and forward."}, created.Steps)
	assert.Equal(t, []string{"test half kneeling press", "test one arm landmine"}, created.Aliases)
	assert.False(t, created.CreatedAt.IsZero())
	assert.False(t, created.UpdatedAt.IsZero())

	// Immediately searchable by alias in SearchExercises.
	ids := searchIDs(t, "test one arm landmine", 10)
	assert.Contains(t, ids, id)
}

func TestCreateExerciseWithoutAliases(t *testing.T) {
	exerciseStore := NewPostgressExerciseStore(testDB)
	id := "test-no-alias-exercise"
	cleanupExercise(t, id)

	input := &models.AdminExercise{
		ID:               id,
		Name:             "Test No Alias Exercise",
		Equipment:        "bodyweight",
		PrimaryMuscle:    "abs",
		SecondaryMuscles: []string{},
		Steps:            []string{},
		Aliases:          []string{},
	}

	var created *models.AdminExercise
	err := exerciseStore.WithTx(context.Background(), func(tx *sql.Tx) error {
		var txErr error
		created, txErr = exerciseStore.CreateExercise(context.Background(), tx, input)
		return txErr
	})
	require.NoError(t, err)
	require.NotNil(t, created)
	assert.NotNil(t, created.Aliases)
	assert.Empty(t, created.Aliases)
}

func TestCreateExerciseConflictsAndRollback(t *testing.T) {
	exerciseStore := NewPostgressExerciseStore(testDB)

	t.Run("duplicate ID returns ErrExerciseIDConflict", func(t *testing.T) {
		input := &models.AdminExercise{
			ID:               "barbell-bench-press",
			Name:             "Unique Name For Duplicate ID Test",
			Equipment:        "barbell",
			PrimaryMuscle:    "chest",
			SecondaryMuscles: []string{},
			Steps:            []string{},
			Aliases:          []string{},
		}
		err := exerciseStore.WithTx(context.Background(), func(tx *sql.Tx) error {
			_, txErr := exerciseStore.CreateExercise(context.Background(), tx, input)
			return txErr
		})
		assert.ErrorIs(t, err, ErrExerciseIDConflict)
	})

	t.Run("duplicate case-insensitive name returns ErrExerciseNameConflict", func(t *testing.T) {
		id := "test-dup-name-id"
		cleanupExercise(t, id)
		input := &models.AdminExercise{
			ID:               id,
			Name:             "BARBELL BENCH PRESS",
			Equipment:        "barbell",
			PrimaryMuscle:    "chest",
			SecondaryMuscles: []string{},
			Steps:            []string{},
			Aliases:          []string{},
		}
		err := exerciseStore.WithTx(context.Background(), func(tx *sql.Tx) error {
			_, txErr := exerciseStore.CreateExercise(context.Background(), tx, input)
			return txErr
		})
		assert.ErrorIs(t, err, ErrExerciseNameConflict)
	})

	t.Run("duplicate alias returns ErrExerciseAliasesConflict and rolls back exercise insert", func(t *testing.T) {
		id := "test-alias-conflict-rollback"
		cleanupExercise(t, id)
		input := &models.AdminExercise{
			ID:               id,
			Name:             "Test Alias Conflict Rollback",
			Equipment:        "barbell",
			PrimaryMuscle:    "hamstrings",
			SecondaryMuscles: []string{},
			Steps:            []string{},
			Aliases:          []string{"rdl"}, // already owned by romanian-deadlift
		}
		err := exerciseStore.WithTx(context.Background(), func(tx *sql.Tx) error {
			_, txErr := exerciseStore.CreateExercise(context.Background(), tx, input)
			return txErr
		})
		assert.ErrorIs(t, err, ErrExerciseAliasesConflict)

		// Verify transaction rolled back and did not leave an orphan exercise row.
		var count int
		require.NoError(t, testDB.QueryRow(`SELECT count(*) FROM exercises WHERE id = $1`, id).Scan(&count))
		assert.Equal(t, 0, count)
	})
}

func TestUpdateExerciseAndAliases(t *testing.T) {
	exerciseStore := NewPostgressExerciseStore(testDB)
	id := "test-update-exercise"
	cleanupExercise(t, id)

	initial := &models.AdminExercise{
		ID:               id,
		Name:             "Test Update Initial",
		Equipment:        "dumbbell",
		PrimaryMuscle:    "biceps",
		SecondaryMuscles: []string{"forearms"},
		Steps:            []string{"Curl up."},
		Aliases:          []string{"test old alias", "test kept alias"},
	}

	var created *models.AdminExercise
	err := exerciseStore.WithTx(context.Background(), func(tx *sql.Tx) error {
		var txErr error
		created, txErr = exerciseStore.CreateExercise(context.Background(), tx, initial)
		return txErr
	})
	require.NoError(t, err)

	// Update fields and replace aliases (remove old, keep one, add new).
	updatedInput := &models.AdminExercise{
		ID:               id,
		Name:             "Test Update Renamed",
		Equipment:        "cable",
		PrimaryMuscle:    "triceps",
		SecondaryMuscles: []string{"chest"},
		Steps:            []string{"Push down.", "Return slowly."},
		Aliases:          []string{"test kept alias", "test new alias"},
	}

	var updated *models.AdminExercise
	err = exerciseStore.WithTx(context.Background(), func(tx *sql.Tx) error {
		var txErr error
		updated, txErr = exerciseStore.UpdateExercise(context.Background(), tx, updatedInput)
		return txErr
	})
	require.NoError(t, err)
	assert.Equal(t, "Test Update Renamed", updated.Name)
	assert.Equal(t, "cable", updated.Equipment)
	assert.Equal(t, "triceps", updated.PrimaryMuscle)
	assert.Equal(t, []string{"chest"}, updated.SecondaryMuscles)
	assert.Equal(t, []string{"Push down.", "Return slowly."}, updated.Steps)
	assert.Equal(t, []string{"test kept alias", "test new alias"}, updated.Aliases)
	assert.Equal(t, created.CreatedAt, updated.CreatedAt, "created_at must be preserved on update")
	assert.False(t, updated.UpdatedAt.Before(created.UpdatedAt))

	// Old alias should be deleted from exercise_aliases.
	var oldAliasCount int
	require.NoError(t, testDB.QueryRow(`SELECT count(*) FROM exercise_aliases WHERE alias = 'test old alias'`).Scan(&oldAliasCount))
	assert.Equal(t, 0, oldAliasCount)

	// Clearing all aliases should succeed and leave 0 aliases.
	updatedInput.Aliases = []string{}
	err = exerciseStore.WithTx(context.Background(), func(tx *sql.Tx) error {
		var txErr error
		updated, txErr = exerciseStore.UpdateExercise(context.Background(), tx, updatedInput)
		return txErr
	})
	require.NoError(t, err)
	assert.Empty(t, updated.Aliases)
}

func TestUpdateExerciseErrors(t *testing.T) {
	exerciseStore := NewPostgressExerciseStore(testDB)

	t.Run("non-existent ID returns ErrNotFound", func(t *testing.T) {
		input := &models.AdminExercise{
			ID:               "does-not-exist-xyz",
			Name:             "Does Not Exist",
			Equipment:        "barbell",
			PrimaryMuscle:    "chest",
			SecondaryMuscles: []string{},
			Steps:            []string{},
			Aliases:          []string{},
		}
		err := exerciseStore.WithTx(context.Background(), func(tx *sql.Tx) error {
			_, txErr := exerciseStore.UpdateExercise(context.Background(), tx, input)
			return txErr
		})
		assert.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("renaming to existing exercise name returns ErrExerciseNameConflict", func(t *testing.T) {
		id := "test-update-name-conflict"
		cleanupExercise(t, id)
		err := exerciseStore.WithTx(context.Background(), func(tx *sql.Tx) error {
			_, txErr := exerciseStore.CreateExercise(context.Background(), tx, &models.AdminExercise{
				ID: id, Name: "Test Unique Original", Equipment: "barbell", PrimaryMuscle: "chest",
				SecondaryMuscles: []string{}, Steps: []string{}, Aliases: []string{},
			})
			return txErr
		})
		require.NoError(t, err)

		err = exerciseStore.WithTx(context.Background(), func(tx *sql.Tx) error {
			_, txErr := exerciseStore.UpdateExercise(context.Background(), tx, &models.AdminExercise{
				ID: id, Name: "barbell bench press", Equipment: "barbell", PrimaryMuscle: "chest",
				SecondaryMuscles: []string{}, Steps: []string{}, Aliases: []string{},
			})
			return txErr
		})
		assert.ErrorIs(t, err, ErrExerciseNameConflict)
	})

	t.Run("conflicting alias returns ErrExerciseAliasesConflict and preserves old aliases", func(t *testing.T) {
		id := "test-update-alias-rollback"
		cleanupExercise(t, id)
		err := exerciseStore.WithTx(context.Background(), func(tx *sql.Tx) error {
			_, txErr := exerciseStore.CreateExercise(context.Background(), tx, &models.AdminExercise{
				ID: id, Name: "Test Alias Rollback Target", Equipment: "barbell", PrimaryMuscle: "chest",
				SecondaryMuscles: []string{}, Steps: []string{}, Aliases: []string{"test safe alias"},
			})
			return txErr
		})
		require.NoError(t, err)

		err = exerciseStore.WithTx(context.Background(), func(tx *sql.Tx) error {
			_, txErr := exerciseStore.UpdateExercise(context.Background(), tx, &models.AdminExercise{
				ID: id, Name: "Test Alias Rollback Target", Equipment: "barbell", PrimaryMuscle: "chest",
				SecondaryMuscles: []string{}, Steps: []string{}, Aliases: []string{"rdl"},
			})
			return txErr
		})
		assert.ErrorIs(t, err, ErrExerciseAliasesConflict)

		// Verify the old alias is still intact after rollback.
		var alias string
		require.NoError(t, testDB.QueryRow(`SELECT alias FROM exercise_aliases WHERE exercise_id = $1`, id).Scan(&alias))
		assert.Equal(t, "test safe alias", alias)
	})
}
