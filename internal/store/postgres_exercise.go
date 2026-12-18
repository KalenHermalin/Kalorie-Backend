package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"main/internal/models"
	"time"

	"github.com/lib/pq"
)

type postgresExerciseStore struct {
	db *sql.DB
}

var uniqueConflictErrorCode = "23505"
var (
	ErrExerciseIDConflict      = errors.New("conflict with exercise id")
	ErrExerciseNameConflict    = errors.New("conflict with exercise name")
	ErrExerciseAliasesConflict = errors.New("conflict with exercise aliases")
)

func NewPostgressExerciseStore(db *sql.DB) *postgresExerciseStore {
	return &postgresExerciseStore{
		db: db,
	}
}

// SearchExercises implements [models.ExerciseRepository].
func (p *postgresExerciseStore) SearchExercises(ctx context.Context, searchTerm string, limit int) ([]*models.Exercise, error) {
	query := `SELECT e.id, e.name, e.equipment, e.primary_muscle, e.secondary_muscles, e.steps, e.created_at, e.updated_at
		FROM exercises e LEFT JOIN exercise_aliases a ON e.id = a.exercise_id
		WHERE e.deleted_at IS NULL
		AND (lower(e.name) LIKE '%' || $1 || '%' OR a.alias LIKE '%' || $1 || '%'
		OR $1 <% lower(e.name) OR $1 <% a.alias)
		GROUP BY e.id
		ORDER BY MIN(
		CASE
			WHEN lower(e.name) = $1 OR a.alias = $1
		THEN 0 -- Exact Match on name or alias
			WHEN lower(e.name) LIKE $1 || '%' OR a.alias LIKE $1 || '%' 
		THEN 1
			WHEN $1 <% lower(e.name) or $1 <% a.alias
		THEN 2
		ELSE 3
		END), MAX(GREATEST(word_similarity($1, lower(e.name)), word_similarity($1, coalesce(a.alias, '')))) DESC, e.name
		LIMIT $2
	`
	exercises := make([]*models.Exercise, 0)

	// `<%` matches when word_similarity >= pg_trgm.word_similarity_threshold (default 0.6). At 0.6 short words
	// with one letter missing don't match (word_similarity('dedlift', 'deadlift') = 0.545), so lower it to 0.5.
	// SET LOCAL only lasts until the transaction ends, so the pooled connection goes back unchanged.
	// The transaction is never committed: it only reads, and the deferred Rollback ends it.
	tx, err := p.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("exercise search begin tx failed: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SET LOCAL pg_trgm.word_similarity_threshold = 0.5`); err != nil {
		return nil, fmt.Errorf("exercise search set similarity threshold failed: %w", err)
	}

	rows, err := tx.QueryContext(ctx, query, searchTerm, limit)
	if err != nil {
		return nil, fmt.Errorf("exercise search query failed: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		e := &models.Exercise{}
		err := rows.Scan(
			&e.ID,
			&e.Name,
			&e.Equipment,
			&e.PrimaryMuscle,
			pq.Array(&e.SecondaryMuscles),
			pq.Array(&e.Steps),
			&e.CreatedAt,
			&e.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("exercise search scan failed: %w", err)
		}
		exercises = append(exercises, e)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("exercise search error: %w", err)
	}

	return exercises, nil

}

func (p *postgresExerciseStore) GetAllExercises(ctx context.Context) ([]*models.AdminExercise, error) {
	query := `SELECT e.id, e.name, e.equipment, e.primary_muscle, e.secondary_muscles, e.steps, e.created_at, e.updated_at, ARRAY(
        SELECT a.alias
        FROM exercise_aliases a
        WHERE a.exercise_id = e.id
    ) AS aliases FROM exercises e
	WHERE e.deleted_at IS NULL
	ORDER BY e.name
	`
	exercises := make([]*models.AdminExercise, 0)

	rows, err := p.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("exercise get all qeury failed: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		e := &models.AdminExercise{}
		err := rows.Scan(
			&e.ID,
			&e.Name,
			&e.Equipment,
			&e.PrimaryMuscle,
			pq.Array(&e.SecondaryMuscles),
			pq.Array(&e.Steps),
			&e.CreatedAt,
			&e.UpdatedAt,
			pq.Array(&e.Aliases),
		)
		if err != nil {
			return nil, fmt.Errorf("exercise get all scan failed: %w", err)
		}
		exercises = append(exercises, e)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("exercise get all error: %w", err)
	}

	return exercises, nil
}
func (p *postgresExerciseStore) GetExercises(ctx context.Context, limit int) ([]*models.AdminExercise, error) {
	query := `SELECT e.id, e.name, e.equipment, e.primary_muscle, e.secondary_muscles, e.steps, e.created_at, e.updated_at, ARRAY(
        SELECT a.alias
        FROM exercise_aliases a
        WHERE a.exercise_id = e.id
    ) AS aliases FROM exercises e
	WHERE e.deleted_at IS NULL
	ORDER BY e.name
	LIMIT $1
	`
	exercises := make([]*models.AdminExercise, 0)

	rows, err := p.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("exercise get all qeury failed: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		e := &models.AdminExercise{}
		err := rows.Scan(
			&e.ID,
			&e.Name,
			&e.Equipment,
			&e.PrimaryMuscle,
			pq.Array(&e.SecondaryMuscles),
			pq.Array(&e.Steps),
			&e.CreatedAt,
			&e.UpdatedAt,
			pq.Array(&e.Aliases),
		)
		if err != nil {
			return nil, fmt.Errorf("exercise get all scan failed: %w", err)
		}
		exercises = append(exercises, e)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("exercise get all error: %w", err)
	}

	return exercises, nil
}

func (p *postgresExerciseStore) CreateExercise(ctx context.Context, tx *sql.Tx, exercise *models.AdminExercise) (*models.AdminExercise, error) {
	query := `
	INSERT INTO exercises (id, name, equipment, primary_muscle, secondary_muscles, steps, created_at, updated_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	RETURNING id, name, equipment, primary_muscle, secondary_muscles, steps, created_at, updated_at
	`
	createdExercise := &models.AdminExercise{}
	err := tx.QueryRowContext(ctx, query, exercise.ID, exercise.Name,
		exercise.Equipment, exercise.PrimaryMuscle,
		pq.Array(exercise.SecondaryMuscles), pq.Array(exercise.Steps), time.Now(), time.Now()).Scan(
		&createdExercise.ID,
		&createdExercise.Name,
		&createdExercise.Equipment,
		&createdExercise.PrimaryMuscle,
		pq.Array(&createdExercise.SecondaryMuscles),
		pq.Array(&createdExercise.Steps),
		&createdExercise.CreatedAt,
		&createdExercise.UpdatedAt,
	)
	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok {
			if pqErr.Code == pq.ErrorCode(uniqueConflictErrorCode) {
				switch pqErr.Constraint {
				case "exercises_pkey":
					return nil, fmt.Errorf("create exercise %s: %w", exercise.ID, ErrExerciseIDConflict)
				case "idx_exercises_name_lower":
					return nil, fmt.Errorf("create exercise %s: %w", exercise.Name, ErrExerciseNameConflict)

				}
			}
		}
		return nil, fmt.Errorf("exercise create scan failed: %w", err)
	}

	newAliases, err := p.AddExerciseAliases(ctx, tx, exercise.Aliases, createdExercise.ID)
	if err != nil {
		return nil, err
	}
	createdExercise.Aliases = newAliases
	return createdExercise, nil
}

func (p *postgresExerciseStore) AddExerciseAliases(ctx context.Context, tx *sql.Tx, aliases []string, exerciseId string) ([]string, error) {
	if len(aliases) == 0 {
		return []string{}, nil
	}
	query := `WITH inserted AS (
  	INSERT INTO exercise_aliases (alias, exercise_id)
 	SELECT a, $2 FROM UNNEST($1::text[]) AS a
  	RETURNING alias
	)
	SELECT COALESCE(ARRAY_AGG(alias ORDER BY alias), '{}') FROM inserted`
	createdAliases := []string{}
	err := tx.QueryRowContext(ctx, query, pq.Array(aliases), exerciseId).Scan(pq.Array(&createdAliases))
	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok {
			if pqErr.Code == pq.ErrorCode(uniqueConflictErrorCode) {
				return nil, fmt.Errorf("add exercise aliases: %w", ErrExerciseAliasesConflict)

			}
			if pqErr.Code == pq.ErrorCode(foreignKeyConstraintErrorCode) {
				return nil, fmt.Errorf("add exercise alias %s: %w", exerciseId, ErrExerciseIDConflict)

			}
		}
		return nil, fmt.Errorf("exercise add aliases scan failed: %w", err)
	}

	return createdAliases, nil
}

func (p *postgresExerciseStore) UpdateExercise(ctx context.Context, tx *sql.Tx, exercise *models.AdminExercise) (*models.AdminExercise, error) {
	query := `
	UPDATE exercises
	SET name=$2, equipment=$3, primary_muscle=$4, secondary_muscles=$5, steps=$6, updated_at=$7
	WHERE id=$1 and deleted_at IS NULL
	RETURNING id, name, equipment, primary_muscle, secondary_muscles, steps, created_at, updated_at
	`
	createdExercise := &models.AdminExercise{}
	err := tx.QueryRowContext(ctx, query, exercise.ID, exercise.Name,
		exercise.Equipment, exercise.PrimaryMuscle,
		pq.Array(exercise.SecondaryMuscles), pq.Array(exercise.Steps), time.Now()).Scan(
		&createdExercise.ID,
		&createdExercise.Name,
		&createdExercise.Equipment,
		&createdExercise.PrimaryMuscle,
		pq.Array(&createdExercise.SecondaryMuscles),
		pq.Array(&createdExercise.Steps),
		&createdExercise.CreatedAt,
		&createdExercise.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("no exercise with id %s: %w", exercise.ID, ErrNotFound)
		}
		if pqErr, ok := err.(*pq.Error); ok {
			if pqErr.Code == pq.ErrorCode(uniqueConflictErrorCode) {
				if pqErr.Constraint == "idx_exercises_name_lower" {

					return nil, fmt.Errorf("update exercise %s: %w", exercise.ID, ErrExerciseNameConflict)
				}

			}
		}
		return nil, fmt.Errorf("exercise update scan failed: %w", err)
	}

	newAliases, err := p.UpdateExerciseAliases(ctx, tx, exercise.Aliases, createdExercise.ID)
	if err != nil {
		return nil, err
	}
	createdExercise.Aliases = newAliases
	return createdExercise, nil
}

func (p *postgresExerciseStore) UpdateExerciseAliases(ctx context.Context, tx *sql.Tx, aliases []string, exerciseId string) ([]string, error) {
	queryDelete := `DELETE FROM exercise_aliases WHERE exercise_id=$1`
	_, err := tx.ExecContext(ctx, queryDelete, exerciseId)
	if err != nil {
		return nil, fmt.Errorf("exercise delete aliases failed: %w", err)

	}
	createdAliases, err := p.AddExerciseAliases(ctx, tx, aliases, exerciseId)

	if err != nil {
		return nil, err
	}
	return createdAliases, nil
}
func (p *postgresExerciseStore) WithTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("transaction begin: %w", err)
	}

	// If the function returns an error, we rollback
	// If it succeeds, we commit
	defer tx.Rollback()

	if err := fn(tx); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("transaction commit: %w", err)
	}
	return nil
}
