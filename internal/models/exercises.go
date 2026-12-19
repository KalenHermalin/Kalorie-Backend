package models

import (
	"context"
	"database/sql"
	"time"
)

type ExerciseRepository interface {
	SearchExercises(ctx context.Context, searchTerm string, limit int) ([]*Exercise, error)
	GetExercises(ctx context.Context, limit int) ([]*AdminExercise, error)
	GetAllExercises(ctx context.Context) ([]*AdminExercise, error)

	CreateExercise(ctx context.Context, tx *sql.Tx, excercise *AdminExercise) (*AdminExercise, error)
	AddExerciseAliases(ctx context.Context, tx *sql.Tx, aliases []string, exerciseId string) ([]string, error)
	UpdateExercise(ctx context.Context, tx *sql.Tx, exercise *AdminExercise) (*AdminExercise, error)
	UpdateExerciseAliases(ctx context.Context, tx *sql.Tx, aliases []string, exerciseId string) ([]string, error)
	WithTx(ctx context.Context, fn func(*sql.Tx) error) error
}

type Exercise struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Equipment        string    `json:"equipment"`
	PrimaryMuscle    string    `json:"primary_muscle"`
	SecondaryMuscles []string  `json:"secondary_muscles"`
	Steps            []string  `json:"steps"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}
type AdminExercise struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Equipment        string    `json:"equipment"`
	PrimaryMuscle    string    `json:"primary_muscle"`
	SecondaryMuscles []string  `json:"secondary_muscles"`
	Steps            []string  `json:"steps"`
	Aliases          []string  `json:"aliases"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}
