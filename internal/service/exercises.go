package service

import (
	"context"
	"database/sql"
	"errors"
	"main/internal/apperrors"
	"main/internal/models"
	"main/internal/store"
	"regexp"
	"strings"
	"unicode/utf8"
)

type ExerciseService struct {
	exerciseStore models.ExerciseRepository
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func NewExerciseService(store models.ExerciseRepository) *ExerciseService {
	return &ExerciseService{exerciseStore: store}
}

func (es *ExerciseService) SearchExercises(ctx context.Context, searchTerm string, limit int) ([]*models.Exercise, error) {
	searchTerm = strings.TrimSpace(searchTerm)
	if utf8.RuneCountInString(searchTerm) < 2 {
		return nil, apperrors.NewBadRequestWithFields(nil, apperrors.FieldError{Field: "q", Problem: "Query is too short. Must be 2 or more characters"})
	}
	if utf8.RuneCountInString(searchTerm) > 50 {
		return nil, apperrors.NewBadRequestWithFields(nil, apperrors.FieldError{Field: "q", Problem: "Query is too long. Max 50 characters"})
	}
	if limit < 0 {
		return nil, apperrors.NewBadRequestWithFields(nil, apperrors.FieldError{Field: "limit", Problem: "limit must be a positive integer"})
	}
	if limit > 50 {
		limit = 50
	}
	escapedSearchTerm := likeEscaper.Replace(searchTerm)
	lowerSearchTerm := strings.ToLower(escapedSearchTerm)
	results, err := es.exerciseStore.SearchExercises(ctx, lowerSearchTerm, limit)
	if err != nil {
		return nil, err
	}
	return results, nil
}

func (es *ExerciseService) GetExercises(ctx context.Context, limit int) ([]*models.AdminExercise, error) {
	var results []*models.AdminExercise
	var err error
	if limit != 0 {
		if limit < 0 {
			return nil, apperrors.NewBadRequestWithFields(nil, apperrors.FieldError{Field: "limit", Problem: "limit must be a positive integer"})
		}
		if limit > 50 {
			limit = 50
		}
		results, err = es.exerciseStore.GetExercises(ctx, limit)

	} else {
		results, err = es.exerciseStore.GetAllExercises(ctx)

	}
	if err != nil {
		return nil, err
	}
	return results, nil
}

func (es *ExerciseService) CreateExercise(ctx context.Context, exercise *models.AdminExercise) (*models.AdminExercise, error) {
	normalizeExercise(exercise)
	if fieldErrs := validateExercise(exercise); len(fieldErrs) > 0 {
		return nil, apperrors.NewBadRequestWithFields(nil, fieldErrs...)
	}
	var createdExercise *models.AdminExercise
	err := es.exerciseStore.WithTx(ctx, func(tx *sql.Tx) error {
		var err error
		createdExercise, err = es.exerciseStore.CreateExercise(ctx, tx, exercise)
		if err != nil {
			if errors.Is(err, store.ErrExerciseIDConflict) {
				return apperrors.NewExerciseConflictWithFields(err, apperrors.FieldError{
					Field:   "id",
					Problem: "an exercise with this ID already exists"})
			} else if errors.Is(err, store.ErrExerciseNameConflict) {
				return apperrors.NewExerciseConflictWithFields(err, apperrors.FieldError{
					Field:   "name",
					Problem: "an exercise with this name already exists",
				})
			} else if errors.Is(err, store.ErrExerciseAliasesConflict) {
				return apperrors.NewExerciseConflictWithFields(err, apperrors.FieldError{
					Field:   "aliases",
					Problem: "one of these aliases is already used by another exercise",
				})
			}
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return createdExercise, nil
}

func (es *ExerciseService) UpdateExercise(ctx context.Context, exercise *models.AdminExercise) (*models.AdminExercise, error) {
	normalizeExercise(exercise)
	if fieldErrs := validateExercise(exercise); len(fieldErrs) > 0 {
		return nil, apperrors.NewBadRequestWithFields(nil, fieldErrs...)
	}
	var updateExercise *models.AdminExercise
	err := es.exerciseStore.WithTx(ctx, func(tx *sql.Tx) error {
		var err error
		updateExercise, err = es.exerciseStore.UpdateExercise(ctx, tx, exercise)
		if err != nil {
			if errors.Is(err, store.ErrExerciseNameConflict) {
				return apperrors.NewExerciseConflictWithFields(err, apperrors.FieldError{Field: "name", Problem: "an exercise with this name already exists"})
			} else if errors.Is(err, store.ErrExerciseAliasesConflict) {
				return apperrors.NewExerciseConflictWithFields(err, apperrors.FieldError{Field: "aliases", Problem: "one of these aliases is already used by another exercise"})
			}
			if errors.Is(err, store.ErrNotFound) {
				return apperrors.New(apperrors.NotFound, err)
			}
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updateExercise, nil
}

var slugRe = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

var validEquipment = map[string]struct{}{
	"bodyweight": {}, "barbell": {}, "dumbbell": {}, "kettlebell": {},
	"ez_bar": {}, "trap_bar": {}, "medicine_ball": {}, "cable": {},
	"machine": {}, "smith_machine": {}, "pull_up_bar": {},
	"resistance_band": {}, "other": {},
}

var validMuscles = map[string]struct{}{
	"chest": {}, "front_delts": {}, "side_delts": {}, "rear_delts": {},
	"biceps": {}, "triceps": {}, "forearms": {}, "traps": {},
	"lats": {}, "upper_back": {}, "lower_back": {}, "abs": {},
	"obliques": {}, "hip_flexors": {}, "glutes": {}, "quads": {},
	"hamstrings": {}, "adductors": {}, "abductors": {}, "calves": {},
}

func validateExercise(e *models.AdminExercise) []apperrors.FieldError {
	var errs []apperrors.FieldError

	if !slugRe.MatchString(e.ID) || len(e.ID) > 100 {
		errs = append(errs, apperrors.FieldError{Field: "id", Problem: "must be lowercase kebab-case (1-100 chars)"})
	}
	if n := utf8.RuneCountInString(e.Name); n < 2 || n > 100 {
		errs = append(errs, apperrors.FieldError{Field: "name", Problem: "must be between 2 and 100 characters"})
	}
	if _, ok := validEquipment[e.Equipment]; !ok {
		errs = append(errs, apperrors.FieldError{Field: "equipment", Problem: "invalid equipment value"})
	}
	if _, ok := validMuscles[e.PrimaryMuscle]; !ok {
		errs = append(errs, apperrors.FieldError{Field: "primary_muscle", Problem: "invalid primary muscle value"})
	}
	for _, m := range e.SecondaryMuscles {
		if _, ok := validMuscles[m]; !ok {
			errs = append(errs, apperrors.FieldError{Field: "secondary_muscles", Problem: "invalid muscle: " + m})
			break
		}
		if m == e.PrimaryMuscle {
			errs = append(errs, apperrors.FieldError{Field: "secondary_muscles", Problem: "cannot include primary_muscle"})
			break
		}
	}
	return errs
}
func normalizeAliases(aliases []string) []string {
	out := make([]string, 0, len(aliases))
	seen := make(map[string]struct{}, len(aliases))
	for _, raw := range aliases {
		clean := strings.ToLower(strings.TrimSpace(raw))
		if clean == "" {
			continue
		}
		if _, exists := seen[clean]; exists {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	return out
}

func normalizeSteps(steps []string) []string {
	out := make([]string, 0, len(steps))
	for _, s := range steps {
		clean := strings.TrimSpace(s)
		if clean != "" {
			out = append(out, clean)
		}
	}
	return out
}

func normalizeExercise(e *models.AdminExercise) {
	e.ID = strings.ToLower(strings.TrimSpace(e.ID))
	e.Name = strings.TrimSpace(e.Name)
	e.Equipment = strings.ToLower(strings.TrimSpace(e.Equipment))
	e.PrimaryMuscle = strings.ToLower(strings.TrimSpace(e.PrimaryMuscle))
	e.Aliases = normalizeAliases(e.Aliases)
	e.Steps = normalizeSteps(e.Steps)
	if e.SecondaryMuscles == nil {
		e.SecondaryMuscles = []string{}
	}
}
