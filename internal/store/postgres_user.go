package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"main/internal/models"
	"maps"
	"slices"
	"time"

	"github.com/lib/pq" // The underscore is required
)

type postgressUserRepo struct {
	db *sql.DB
}

var ErrNoRowsAffected = errors.New("no rows affected")
var ErrNotFound = errors.New("no row found")
var ErrUserForeignKeyConstraint = errors.New("no user exists")
var ErrScanLimitReached = errors.New("scan limit reached")
var foreignKeyConstraintErrorCode = "23503"

func NewPostgressUserStore(db *sql.DB) *postgressUserRepo {
	return &postgressUserRepo{
		db: db,
	}

}

// UpsertUserWeightLog updates or inserts a users weight log into the database.
// It returns an error if something goes wrong and rollsback the transaction
//
// # Parameters
//   - ctx is a [context.Context] retrieved from the http request
//   - tx is a non-nil *[sql.Tx]
//   - userId is a non empty string that is a in the users table (valid user)
//   - payload is a non-nil *[models.WeightLog]
//
// # Errors
//   - Returns [ErrUserForeignKeyConstraint] if the userId provided is no longer in the database, happens when a user deletes account but a session, with a valid access token, is still available on another device. (rare because of 15 min validity)
//   - Returns [ErrNoRowsAffected] when payload.updated_at is older than stored weightlog. Happens when another device synced a newer log data
//   - Returns fmt.error for any other errors
func (us *postgressUserRepo) UpsertUserWeightLog(ctx context.Context, tx *sql.Tx, userId string, payload *models.WeightLog) error {
	query := `
        INSERT INTO weight_logs (id, user_id, weight_kg, log_date, updated_at, deleted_at)
        VALUES ($1, $2, $3, $4, $5, $6)
        ON CONFLICT (user_id, log_date) 
        DO UPDATE SET 
            weight_kg = EXCLUDED.weight_kg,
            updated_at = EXCLUDED.updated_at,
            deleted_at = EXCLUDED.deleted_at
        WHERE EXCLUDED.updated_at > weight_logs.updated_at;`

	res, err := tx.ExecContext(ctx, query,
		payload.ID,        // $1
		userId,            // $2
		payload.WeightKg,  // $3
		payload.LogDate,   // $4
		payload.UpdatedAt, // $5
		payload.DeletedAt, // $6
	)
	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok {
			if pqErr.Code == pq.ErrorCode(foreignKeyConstraintErrorCode) {
				return fmt.Errorf("upsert weight log for user %s: %w", userId, ErrUserForeignKeyConstraint)

			}
		}
		return fmt.Errorf("upsert weight log for %s: %w", userId, err)
	}

	rowsAff, _ := res.RowsAffected()
	if rowsAff == 0 {
		return fmt.Errorf("upsert weight log for %s: %w", userId, ErrNoRowsAffected)
	}
	return nil

}

// GetUserWeightLogById retrieves a users weight log by the log id
// It returns a tuple of ([*models.WeightLog], [error]), one of which is nil, and one will have a value.
// Standard is to check if err == nil, then access weight log
//
// # Parameters
//   - ctx is a [context.Context] retrieved from the http request
//   - tx is a non-nil *[sql.Tx]
//   - userId is a non empty string that is a in the users table (valid user)
//   - logId is a non empty string of a weight log stored in the database
//
// # Errors
//   - Returns [ErrUserForeignKeyConstraint] if the userId provided is no longer in the database, happens when a user deletes account but a session, with a valid access token, is still available on another device. (rare because of 15 min validity)
//   - Returns [ErrNotFound] when no log with the specified id is found.
//   - Returns fmt.error for any other errors
func (us *postgressUserRepo) GetUserWeightLogById(ctx context.Context, tx *sql.Tx, userId string, logId string) (*models.WeightLog, error) {
	query := `
	SELECT id, weight_kg, to_char(log_date, 'YYYY-MM-DD'), updated_at, deleted_at
	FROM weight_logs
	WHERE user_id = $1 AND id = $2;`

	log := &models.WeightLog{}
	err := tx.QueryRowContext(ctx, query, userId, logId).Scan(
		&log.ID,
		&log.WeightKg,
		&log.LogDate,
		&log.UpdatedAt,
		&log.DeletedAt,
	)

	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok {
			if pqErr.Code == pq.ErrorCode(foreignKeyConstraintErrorCode) {
				return nil, fmt.Errorf("get weight log %s for user %s: %w", logId, userId, ErrUserForeignKeyConstraint)
			}
		}
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("get weight log %s for user %s: %w", logId, userId, ErrNotFound)
		}
		return nil, fmt.Errorf("get weight log %s for user %s: %w", logId, userId, err)
	}

	return log, nil
}

// GetUserWeightLogs retrieves all users weight logs
// It returns a tuple of ([][*models.WeightLog], [error]), one of which is nil, and one will have a value.
// Standard is to check if err == nil, then access weight log
//
// # Parameters
//   - ctx is a [context.Context] retrieved from the http request
//   - tx is a non-nil *[sql.Tx]
//   - userId is a non empty string that is a in the users table (valid user)
//
// # Errors
//   - Returns [ErrUserForeignKeyConstraint] if the userId provided is no longer in the database, happens when a user deletes account but a session, with a valid access token, is still available on another device. (rare because of 15 min validity)
//   - Returns fmt.error for any other errors
func (us *postgressUserRepo) GetUserWeightLogs(ctx context.Context, tx *sql.Tx, userId string) ([]*models.WeightLog, error) {
	query := `
    SELECT id, weight_kg, to_char(log_date, 'YYYY-MM-DD'), updated_at, deleted_at
    FROM weight_logs
    WHERE user_id = $1
    ORDER BY log_date DESC;` // Good practice to sort by date

	rows, err := tx.QueryContext(ctx, query, userId)
	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok {
			if pqErr.Code == pq.ErrorCode(foreignKeyConstraintErrorCode) {
				return nil, fmt.Errorf("get weight logs for user %s: %w", userId, ErrUserForeignKeyConstraint)
			}
		}
		return nil, fmt.Errorf("get weight logs %s: %w", userId, err)
	}
	defer rows.Close() // Critical: Always close rows to free up DB connections

	var logs []*models.WeightLog

	for rows.Next() {
		log := &models.WeightLog{}
		err := rows.Scan(
			&log.ID,
			&log.WeightKg,
			&log.LogDate,
			&log.UpdatedAt,
			&log.DeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("get weight logs scan %s: %w", userId, err)
		}
		logs = append(logs, log)
	}

	// Check for errors that occurred during iteration
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("get weight logs %s: %w", userId, err)
	}

	return logs, nil
}

// GetUserSettings retrieves the specified users settings
// It returns a tuple of ([*models.UserSettings], [error]), one of which is nil, and one will have a value.
// Standard is to check if err == nil, then access user settings
//
// # Parameters
//   - ctx is a [context.Context] retrieved from the http request
//   - tx is a non-nil *[sql.Tx]
//   - userId is a non empty string that is a in the users table (valid user)
//
// # Errors
//   - Returns [ErrNotFound] when no setting row is found.
//   - Returns fmt.error for any other errors
func (us *postgressUserRepo) GetUserSettings(ctx context.Context, tx *sql.Tx, userId string) (*models.UserSettings, error) {

	query := `
SELECT 
    units, 
    calories_target, 
    protein_target, 
    carbs_target, 
    fat_target, 
    updated_at, 
    deleted_at, 
    theme 
FROM user_settings 
WHERE user_id = $1;`

	settings := &models.UserSettings{}
	err := tx.QueryRowContext(ctx, query, userId).Scan(
		&settings.Units,          // string
		&settings.CaloriesTarget, // int
		&settings.ProteinTarget,  // int
		&settings.CarbsTarget,    // int
		&settings.FatTarget,      // int
		&settings.UpdatedAt,      // time.Time
		&settings.DeletedAt,      // *time.Time (pointer handles the NULL)
		&settings.Theme,          // string
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("get settings %s: %w", userId, ErrNotFound)
		}
		return nil, fmt.Errorf("get settings %s: %w", userId, err)
	}
	return settings, nil

}

// UpdateUserSettings updates a users setting in the database
// It returns an [error] if something goes wrong.
// Standard is to check if err == nil, then proceed
//
// # Parameters
//   - ctx is a [context.Context] retrieved from the http request
//   - tx is a non-nil *[sql.Tx]
//   - userId is a non empty string that is a in the users table (valid user)
//   - settings is a non nil *[models.UserSettings]
//
// # Errors
//   - Returns [ErrNoRowsAffected] when the settings.updated_at is older than the store updated_at. Happens when another device changed the settings
//   - Returns fmt.error for any other errors
func (us *postgressUserRepo) UpdateUserSettings(ctx context.Context, tx *sql.Tx, userId string, settings *models.UserSettings) error {

	// 1. Upsert User (Update last_login if you have that column)
	query := `UPDATE user_settings 
          SET units = $2, calories_target = $3, protein_target = $4, carbs_target = $5, fat_target = $6, updated_at = $7, deleted_at = $8, theme = $9 
          WHERE user_id = $1 AND $7 > updated_at`
	res, err := tx.ExecContext(ctx, query, userId, settings.Units, settings.CaloriesTarget, settings.ProteinTarget, settings.CarbsTarget, settings.FatTarget, settings.UpdatedAt, settings.DeletedAt, settings.Theme)
	if err != nil {

		return fmt.Errorf("update settings %s: %w", userId, err)
	}

	rowsAff, _ := res.RowsAffected()
	if rowsAff == 0 {
		return fmt.Errorf("update settings %s: %w", userId, ErrNoRowsAffected)
	}
	return nil

}

// UpsertUserExerciseLog updates or inserts a users exercise log and its sets
// It returns a [error] if something goes wrong
// Standard is to check if err == nil, then continue
//
// # Parameters
//   - ctx is a [context.Context] retrieved from the http request
//   - tx is a non-nil *[sql.Tx]
//   - userId is a non empty string that is a in the users table (valid user)
//   - payload is a non-nil *[models.FullExerciseLog]
//
// # Errors
//   - Returns [ErrUserForeignKeyConstraint] if the userId provided is no longer in the database, happens when a user deletes account but a session, with a valid access token, is still available on another device. (rare because of 15 min validity)
//   - Returns [ErrNoRowsAffected] when the upsert for the log fails, meaing there is a newer log version
//   - Returns fmt.error for any other errors
func (us *postgressUserRepo) UpsertUserExerciseLog(ctx context.Context, tx *sql.Tx, userId string, payload *models.FullExerciseLog) error {
	query := `
INSERT INTO exercise_logs (id, user_id, exercise_id, created_at, updated_at, deleted_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (id) 
DO UPDATE SET
    exercise_id = EXCLUDED.exercise_id,
    updated_at = EXCLUDED.updated_at,
    deleted_at = EXCLUDED.deleted_at
WHERE EXCLUDED.updated_at > exercise_logs.updated_at AND exercise_logs.user_id = EXCLUDED.user_id
RETURNING id;`

	var id string
	err := tx.QueryRowContext(ctx, query,
		payload.ExerciseLog.ID,         // $1
		userId,                         // $2
		payload.ExerciseLog.ExerciseId, // $3
		payload.ExerciseLog.CreatedAt,  // $4
		payload.ExerciseLog.UpdatedAt,  // $5
		payload.ExerciseLog.DeletedAt,  // $6
	).Scan(&id)

	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok {
			if pqErr.Code == pq.ErrorCode(foreignKeyConstraintErrorCode) {
				return fmt.Errorf("upsert exercise log %s for user %s: %w", payload.ExerciseLog.ID, userId, ErrUserForeignKeyConstraint)
			}
		}
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("upsert exercise log %s: %w", userId, ErrNoRowsAffected)

		}
		return fmt.Errorf("upsert exercise log %s: %w", userId, err)
	}
	err = us.upsertUserExerciseSets(ctx, tx, id, payload.ExerciseSets)
	if err != nil {
		return err
	}

	return nil

}
func (us *postgressUserRepo) upsertUserExerciseSets(ctx context.Context, tx *sql.Tx, parentId string, payload []*models.ExerciseSet) error {
	if payload == nil {
		return errors.New("upsert exercise sets: nil payload")
	}

	query := `
INSERT INTO exercise_sets (id, log_id, set_number, weight, reps, updated_at, deleted_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (id) 
DO UPDATE SET
	set_number = EXCLUDED.set_number,
	reps = EXCLUDED.reps,
	updated_at = EXCLUDED.updated_at,
	weight = EXCLUDED.weight,
	deleted_at = EXCLUDED.deleted_at
WHERE $2 = exercise_sets.log_id;`

	for _, set := range payload {

		_, err := tx.ExecContext(ctx, query,
			set.ID,         // $1
			parentId,       // $2
			set.Set_number, // $3
			set.Weight,     // $4
			set.Reps,       //$5
			set.UpdatedAt,  // $6
			set.DeletedAt,  // $7
		)
		if err != nil {
			return fmt.Errorf("upsert exercise set %s: %w", set.ID, err)
		}
	}

	return nil

}

type nullableSet struct {
	setID        sql.NullString
	setNumber    sql.NullInt32
	setWeight    sql.NullFloat64
	setReps      sql.NullInt32
	setUpdatedAt *time.Time
	setDeletedAt *time.Time
}

func (us *postgressUserRepo) GetUserExerciseLogs(ctx context.Context, tx *sql.Tx, userId string) ([]*models.FullExerciseLog, error) {

	joinQuery := `
		SELECT el.id, el.exercise_id, el.created_at, el.updated_at, el.deleted_at,
		es.id, es.set_number, es.weight, es.reps, es.updated_at, es.deleted_at
		FROM exercise_logs AS el
		LEFT JOIN exercise_sets AS es
			ON el.id = es.log_id
		WHERE el.user_id = $1
		ORDER BY el.id;`
	rows, err := tx.QueryContext(ctx, joinQuery, userId)
	if err != nil {
		return nil, fmt.Errorf("get exercise logs %s: %w", userId, err)
	}
	logMaps := map[string]*models.FullExerciseLog{}

	defer rows.Close()
	for rows.Next() {
		log := &models.ExerciseLog{}
		set := &nullableSet{}

		err := rows.Scan(
			&log.ID,
			&log.ExerciseId,
			&log.CreatedAt,
			&log.UpdatedAt,
			&log.DeletedAt,
			&set.setID,
			&set.setNumber,
			&set.setWeight,
			&set.setReps,
			&set.setUpdatedAt,
			&set.setDeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("get exercise logs scan %s: %w", userId, err)
		}
		if logMaps[log.ID] == nil {
			logMaps[log.ID] = &models.FullExerciseLog{}
			logMaps[log.ID].ExerciseLog = log
			logMaps[log.ID].ExerciseSets = []*models.ExerciseSet{}
		}
		if set.setID.Valid {
			eset := &models.ExerciseSet{
				ID:         set.setID.String,
				LogId:      log.ID,
				Set_number: int(set.setNumber.Int32),
				Weight:     float32(set.setWeight.Float64),
				Reps:       int(set.setReps.Int32),
				UpdatedAt:  *set.setUpdatedAt,
				DeletedAt:  set.setDeletedAt,
			}
			logMaps[log.ID].ExerciseSets = append(logMaps[log.ID].ExerciseSets, eset)

		}
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("get exercise logs %s: %w", userId, rows.Err())
	}
	return slices.Collect(maps.Values(logMaps)), nil

}

// Returns the full Exercise Log including sets
func (us *postgressUserRepo) GetUserExerciseLogById(ctx context.Context, tx *sql.Tx, userId, logId string) (*models.FullExerciseLog, error) {
	queryExerciseLog := `
    SELECT id, exercise_id, created_at, updated_at, deleted_at
    FROM exercise_logs
    WHERE user_id = $1 and id = $2
    ORDER BY created_at DESC;` // Good practice to sort by date

	log := &models.FullExerciseLog{}
	log.ExerciseLog = &models.ExerciseLog{}
	err := tx.QueryRowContext(ctx, queryExerciseLog, userId, logId).Scan(
		&log.ExerciseLog.ID,
		&log.ExerciseLog.ExerciseId,
		&log.ExerciseLog.CreatedAt,
		&log.ExerciseLog.UpdatedAt,
		&log.ExerciseLog.DeletedAt,
	)
	if err != nil {

		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("get exercise log %s for user %s: %w", logId, userId, ErrNotFound)
		}
		return nil, fmt.Errorf("get exercise log %s for user %s: %w", logId, userId, err)
	}

	log.ExerciseSets, err = us.getUserExerciseSetsByLogId(ctx, tx, logId)
	if err != nil {
		return nil, err
	}

	return log, nil

}

func (us *postgressUserRepo) getUserExerciseSetsByLogId(ctx context.Context, tx *sql.Tx, logId string) ([]*models.ExerciseSet, error) {
	queryExerciseSet := `
    SELECT id, log_id, set_number, weight, reps, updated_at, deleted_at
    FROM exercise_sets WHERE log_id = $1
`
	sets := make([]*models.ExerciseSet, 0)
	rows, err := tx.QueryContext(ctx, queryExerciseSet, logId)
	if err != nil {
		return nil, fmt.Errorf("get exercise set by log %s: %w", logId, err)
	}
	defer rows.Close()
	for rows.Next() {
		set := &models.ExerciseSet{}
		scanErr := rows.Scan(
			&set.ID,
			&set.LogId,
			&set.Set_number,
			&set.Weight,
			&set.Reps,
			&set.UpdatedAt,
			&set.DeletedAt,
		)
		if scanErr != nil {
			return nil, fmt.Errorf("get exercise set by log %s scan: %w", logId, scanErr)
		}
		sets = append(sets, set)
	}
	rowErr := rows.Err()
	if rowErr != nil {
		return nil, fmt.Errorf("get exercise set by log %s: %w", logId, rowErr)
	}

	return sets, nil

}

func (us *postgressUserRepo) UpsertUserFoodLog(ctx context.Context, tx *sql.Tx, userId string, payload *models.FullFoodLog) error {
	query := `
INSERT INTO food_logs (id, user_id, time, name, created_at, updated_at, deleted_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (id) 
DO UPDATE SET
    name = EXCLUDED.name,
    time = EXCLUDED.time,
    updated_at = EXCLUDED.updated_at,
    deleted_at = EXCLUDED.deleted_at
WHERE EXCLUDED.updated_at > food_logs.updated_at AND food_logs.user_id = EXCLUDED.user_id
RETURNING id;`

	var id string
	err := tx.QueryRowContext(ctx, query,
		payload.FoodLog.ID,        // $1
		userId,                    // $2
		payload.FoodLog.Time,      // $3
		payload.FoodLog.Name,      // $4
		payload.FoodLog.CreatedAt, // $5
		payload.FoodLog.UpdatedAt, // $6
		payload.FoodLog.DeletedAt, // $7
	).Scan(&id)
	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok {
			if pqErr.Code == pq.ErrorCode(foreignKeyConstraintErrorCode) {
				return fmt.Errorf("upsert food log %s for user %s: %w", payload.FoodLog.ID, userId, ErrUserForeignKeyConstraint)
			}
		}
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("upsert food log %s: %w", userId, ErrNoRowsAffected)

		}
		return fmt.Errorf("upsert food log %s for user %s: %w", payload.FoodLog.ID, userId, err)
	}
	err = us.upsertUserFoodLogEntry(ctx, tx, payload.FoodLogEntries, id)
	if err != nil {

		return err
	}
	return nil

}

func (us *postgressUserRepo) upsertUserFoodLogEntry(ctx context.Context, tx *sql.Tx, payload []*models.FoodLogEntry, logId string) error {
	if payload == nil {
		return errors.New("upsert food log entry: nil payload")
	}

	query := `
INSERT INTO food_log_items (id, log_id, food_id, food_name, serving_id, quantity, unit, cal, fat, carbs, protein, updated_at, deleted_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
ON CONFLICT (id) 
DO UPDATE SET
    food_name = EXCLUDED.food_name,
    serving_id = EXCLUDED.serving_id,
    quantity = EXCLUDED.quantity,
    unit = EXCLUDED.unit,
    cal = EXCLUDED.cal,
    fat = EXCLUDED.fat,
    carbs = EXCLUDED.carbs,
    protein = EXCLUDED.protein,
    updated_at = EXCLUDED.updated_at,
    deleted_at = EXCLUDED.deleted_at
WHERE EXCLUDED.log_id = food_log_items.log_id`

	for _, entry := range payload {

		_, err := tx.ExecContext(ctx, query,
			entry.ID,        // $1
			logId,           // $2
			entry.FoodId,    // $3
			entry.FoodName,  // $4
			entry.ServingId, //$5
			entry.Quantity,  // $6
			entry.Unit,      // $7
			entry.Cal,       // $8,
			entry.Fat,       // $9,
			entry.Carbs,     // $10,
			entry.Protein,   // $ 11
			entry.UpdatedAt, // $12
			entry.DeletedAt, // $13
		)
		if err != nil {
			return fmt.Errorf("upsert food log entry %s: %w", entry.ID, err)
		}
	}

	return nil

}

type nullableEntry struct {
	ID        sql.NullString
	FoodId    sql.NullString
	FoodName  sql.NullString
	ServingId sql.NullString
	Unit      sql.NullString
	Cal       sql.NullInt32
	Fat       sql.NullFloat64
	Carbs     sql.NullFloat64
	Protein   sql.NullFloat64
	Quantity  sql.NullFloat64
	UpdatedAt *time.Time
	DeletedAt *time.Time
}

func (us *postgressUserRepo) GetUserFoodLogs(ctx context.Context, tx *sql.Tx, userId string) ([]*models.FullFoodLog, error) {
	joinQuery := `
		SELECT fl.id, fl.time, fl.name, fl.created_at, fl.updated_at, fl.deleted_at,
		fe.id, fe.food_id, fe.food_name, fe.serving_id, fe.quantity, fe.unit, fe.cal, fe.fat, fe.carbs, fe.protein, fe.updated_at, fe.deleted_at
		FROM food_logs AS fl
		LEFT JOIN food_log_items AS fe
			ON fl.id = fe.log_id
		WHERE fl.user_id = $1
		ORDER BY fl.id;`

	rows, err := tx.QueryContext(ctx, joinQuery, userId)
	if err != nil {
		return nil, fmt.Errorf("get food logs %s: %w", userId, err)
	}

	logMaps := map[string]*models.FullFoodLog{}

	defer rows.Close()
	for rows.Next() {
		log := &models.FoodLog{}
		entry := &nullableEntry{}

		err := rows.Scan(
			&log.ID,
			&log.Time,
			&log.Name,
			&log.CreatedAt,
			&log.UpdatedAt,
			&log.DeletedAt,
			&entry.ID,
			&entry.FoodId,
			&entry.FoodName,
			&entry.ServingId,
			&entry.Quantity,
			&entry.Unit,
			&entry.Cal,
			&entry.Fat,
			&entry.Carbs,
			&entry.Protein,
			&entry.UpdatedAt,
			&entry.DeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("get food logs scan %s: %w", userId, err)
		}
		if logMaps[log.ID] == nil {
			logMaps[log.ID] = &models.FullFoodLog{}
			logMaps[log.ID].FoodLog = log
			logMaps[log.ID].FoodLogEntries = []*models.FoodLogEntry{}
		}
		if entry.ID.Valid {
			eset := &models.FoodLogEntry{
				ID:        entry.ID.String,
				LogId:     log.ID,
				FoodId:    entry.FoodId.String,
				FoodName:  entry.FoodName.String,
				ServingId: entry.ServingId.String,
				Unit:      entry.Unit.String,
				Cal:       int(entry.Cal.Int32),
				Fat:       float32(entry.Fat.Float64),
				Carbs:     float32(entry.Carbs.Float64),
				Protein:   float32(entry.Protein.Float64),
				Quantity:  float32(entry.Quantity.Float64),
				UpdatedAt: *entry.UpdatedAt,
				DeletedAt: entry.DeletedAt,
			}
			logMaps[log.ID].FoodLogEntries = append(logMaps[log.ID].FoodLogEntries, eset)

		}
	}
	// Check for errors that occurred during iteration
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("get food logs %s: %w", userId, err)
	}

	return slices.Collect(maps.Values(logMaps)), nil

}

func (us *postgressUserRepo) GetUserFoodLogById(ctx context.Context, tx *sql.Tx, userId, logId string) (*models.FullFoodLog, error) {
	queryFoodLog := `
    SELECT id, time, name, created_at, updated_at, deleted_at
    FROM food_logs
    WHERE user_id = $1 AND id = $2;`

	log := &models.FullFoodLog{}
	log.FoodLog = &models.FoodLog{}
	err := tx.QueryRowContext(ctx, queryFoodLog, userId, logId).Scan(
		&log.FoodLog.ID,
		&log.FoodLog.Time,
		&log.FoodLog.Name,
		&log.FoodLog.CreatedAt,
		&log.FoodLog.UpdatedAt,
		&log.FoodLog.DeletedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("get food log %s for user %s: %w", logId, userId, ErrNotFound)
		}
		return nil, fmt.Errorf("get food log %s for user %s: %w", logId, userId, err)
	}

	log.FoodLogEntries, err = us.getUserFoodLogEntriesByLogId(ctx, tx, logId)
	if err != nil {
		return nil, err
	}

	return log, nil

}

func (us *postgressUserRepo) getUserFoodLogEntriesByLogId(ctx context.Context, tx *sql.Tx, logId string) ([]*models.FoodLogEntry, error) {
	queryFoodLogEntries := `
    SELECT id, log_id, food_id, food_name, serving_id, quantity, unit, cal, fat, carbs, protein, updated_at, deleted_at
    FROM food_log_items WHERE log_id = $1
`
	entries := make([]*models.FoodLogEntry, 0)
	rows, err := tx.QueryContext(ctx, queryFoodLogEntries, logId)
	if err != nil {
		return nil, fmt.Errorf("get food log entry for log %s: %w", logId, err)
	}
	defer rows.Close()
	for rows.Next() {
		entry := &models.FoodLogEntry{}
		scanErr := rows.Scan(
			&entry.ID,
			&entry.LogId,
			&entry.FoodId,
			&entry.FoodName,
			&entry.ServingId,
			&entry.Quantity,
			&entry.Unit,
			&entry.Cal,
			&entry.Fat,
			&entry.Carbs,
			&entry.Protein,
			&entry.UpdatedAt,
			&entry.DeletedAt,
		)
		if scanErr != nil {
			return nil, fmt.Errorf("get food log entry scan for log %s: %w", logId, scanErr)
		}
		entries = append(entries, entry)
	}
	rowErr := rows.Err()
	if rowErr != nil {
		return nil, fmt.Errorf("get food log entry for log %s: %w", logId, rowErr)
	}

	return entries, nil

}

// UpsertUserWorkoutTemplate updates or inserts a users workouts templates
// It returns a [error] if something goes wrong
// Standard is to check if err == nil, then continue
//
// # Parameters
//   - ctx is a [context.Context] retrieved from the http request
//   - tx is a non-nil *[sql.Tx]
//   - userId is a non empty string that is a in the users table (valid user)
//   - payload is a non-nil *[models.WorkoutTemplate]
//
// # Errors
//   - Returns [ErrUserForeignKeyConstraint] if the userId provided is no longer in the database, happens when a user deletes account but a session, with a valid access token, is still available on another device. (rare because of 15 min validity)
//   - Returns [ErrNoRowsAffected] when the upsert for the template fails, meaing there is a newer log version
//   - Returns fmt.error for any other errors
func (us *postgressUserRepo) UpsertUserWorkoutTemplate(ctx context.Context, tx *sql.Tx, userId string, payload *models.WorkoutTemplate) error {
	query := `
INSERT INTO workout_templates (id, user_id, template_name, exercises, created_at, updated_at, deleted_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (id) 
DO UPDATE SET
    template_name = EXCLUDED.template_name,
    exercises = EXCLUDED.exercises,
    updated_at = EXCLUDED.updated_at,
    deleted_at = EXCLUDED.deleted_at
WHERE EXCLUDED.updated_at > workout_templates.updated_at AND workout_templates.user_id = EXCLUDED.user_id
RETURNING id;`

	var id string
	err := tx.QueryRowContext(ctx, query,
		payload.ID, // $1
		userId,     // $2
		payload.Name,
		payload.Exercises,
		payload.CreatedAt,
		payload.UpdatedAt,
		payload.DeletedAt,
	).Scan(&id)

	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok {
			if pqErr.Code == pq.ErrorCode(foreignKeyConstraintErrorCode) {
				return fmt.Errorf("upsert workout template %s for user %s: %w", payload.ID, userId, ErrUserForeignKeyConstraint)
			}
		}
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("upsert workout template %s: %w", userId, ErrNoRowsAffected)

		}
		return fmt.Errorf("upsert workout template %s: %w", userId, err)
	}

	return nil

}
func (us *postgressUserRepo) GetUserWorkoutTemplateById(ctx context.Context, tx *sql.Tx, userId, templateId string) (*models.WorkoutTemplate, error) {
	query := `
    SELECT id, template_name, exercises, created_at, updated_at, deleted_at
    FROM workout_templates
    WHERE user_id = $1 AND id = $2;`

	template := &models.WorkoutTemplate{}
	err := tx.QueryRowContext(ctx, query, userId, templateId).Scan(
		&template.ID,
		&template.Name,
		&template.Exercises,
		&template.CreatedAt,
		&template.UpdatedAt,
		&template.DeletedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("get workout template %s for user %s: %w", templateId, userId, ErrNotFound)
		}
		return nil, fmt.Errorf("get workout template %s for user %s: %w", templateId, userId, err)
	}

	return template, nil

}

func (us *postgressUserRepo) GetUserWorkoutTemplates(ctx context.Context, tx *sql.Tx, userId string) ([]*models.WorkoutTemplate, error) {
	selectQuery := `
		SELECT id, template_name, exercises, created_at, updated_at, deleted_at
    FROM workout_templates
    WHERE user_id = $1
	ORDER BY created_at DESC;`

	rows, err := tx.QueryContext(ctx, selectQuery, userId)
	if err != nil {
		return nil, fmt.Errorf("get workout templates for user %s: %w", userId, err)
	}

	templates := []*models.WorkoutTemplate{}

	defer rows.Close()
	for rows.Next() {
		template := &models.WorkoutTemplate{}

		err := rows.Scan(
			&template.ID,
			&template.Name,
			&template.Exercises,
			&template.CreatedAt,
			&template.UpdatedAt,
			&template.DeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("get user template scan user %s: %w", userId, err)
		}
		templates = append(templates, template)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get user template row user %s: %w", userId, err)
	}
	return templates, nil
}

func (us *postgressUserRepo) UpdateUserEntitlement(ctx context.Context, userId string, expires_at int64) error {
	query := `UPDATE users 
	SET premium_expires_at=$2
	WHERE id = $1`

	res, err := us.db.ExecContext(ctx, query, userId, time.UnixMilli(expires_at))
	if err != nil {
		return fmt.Errorf("update entitlement for user %s: %w", userId, err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("update user entitlement user %s, not exist: %w", userId, ErrNoRowsAffected)
	}
	return nil
}

func (us *postgressUserRepo) CheckAndIncrementScan(ctx context.Context, userId, date string, limit int) (int, error) {
	query := `UPDATE users SET 
	scan_count =
	CASE
		WHEN premium_expires_at > now() THEN 0
		WHEN scan_count_date IS DISTINCT FROM $2::date THEN 1
		WHEN scan_count < $3 THEN scan_count + 1
		ELSE scan_count
	END,
	scan_count_date = 
	CASE
		WHEN scan_count_date IS DISTINCT FROM $2::date THEN  $2::date
		ELSE scan_count_date
	END
	WHERE id=$1 AND (scan_count < $3 OR scan_count_date IS DISTINCT FROM $2::date OR premium_expires_at > now())
	RETURNING scan_count
	`
	var scanCount int
	err := us.db.QueryRowContext(ctx, query, userId, date, limit).Scan(&scanCount)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrScanLimitReached
		}
		return 0, fmt.Errorf("check and increment scan %s: %w", userId, err)
	}
	return scanCount, nil
}

func (us *postgressUserRepo) DecrementScan(ctx context.Context, userId, date string) (int, error) {
	query := `UPDATE users SET 
	scan_count = scan_count-1
	WHERE id=$1 AND scan_count > 0 AND scan_count_date=$2
	RETURNING scan_count
	`
	var scanCount int
	err := us.db.QueryRowContext(ctx, query, userId, date).Scan(&scanCount)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("decrement scan %s: %w", userId, err)
	}
	return scanCount, nil
}

func (us *postgressUserRepo) CheckScanCount(ctx context.Context, userId, date string) (int, error) {
	query := `SELECT scan_count FROM users
	WHERE id=$1 AND scan_count_date=$2
	`
	var scanCount int
	err := us.db.QueryRowContext(ctx, query, userId, date).Scan(&scanCount)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("check scan %s: %w", userId, err)
	}
	return scanCount, nil
}

func (us *postgressUserRepo) WithTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := us.db.BeginTx(ctx, nil)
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
