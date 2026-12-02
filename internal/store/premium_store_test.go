package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Integration tests for the premium entitlement column and the daily scan limit.
// The scan queries take "today" as a parameter, so these tests use fixed dates.
// Premium is compared against the database's now(), so premium dates are set relative to the real clock.

const (
	scanDay   = "2026-11-20"
	scanPrev  = "2026-11-19"
	scanLimit = 3
)

// setScanState writes scan_count and scan_count_date directly, to start a test from a known state.
func setScanState(t *testing.T, userID string, count int, date string) {
	t.Helper()
	_, err := testDB.Exec(`UPDATE users SET scan_count = $2, scan_count_date = $3::date WHERE id = $1`, userID, count, date)
	require.NoError(t, err)
}

// setPremium writes premium_expires_at directly. A nil value clears it.
func setPremium(t *testing.T, userID string, expiresAt *time.Time) {
	t.Helper()
	_, err := testDB.Exec(`UPDATE users SET premium_expires_at = $2 WHERE id = $1`, userID, expiresAt)
	require.NoError(t, err)
}

// readScanState returns the stored scan_count and scan_count_date ("" when NULL).
func readScanState(t *testing.T, userID string) (int, string) {
	t.Helper()
	var count int
	var date *time.Time
	require.NoError(t, testDB.QueryRow(`SELECT scan_count, scan_count_date FROM users WHERE id = $1`, userID).Scan(&count, &date))
	if date == nil {
		return count, ""
	}
	return count, date.Format("2006-01-02")
}

func readPremium(t *testing.T, userID string) *time.Time {
	t.Helper()
	var expiresAt *time.Time
	require.NoError(t, testDB.QueryRow(`SELECT premium_expires_at FROM users WHERE id = $1`, userID).Scan(&expiresAt))
	return expiresAt
}

func scan(userID, date string) (int, error) {
	return NewPostgressUserStore(testDB).CheckAndIncrementScan(context.Background(), userID, date, scanLimit)
}

// ---------- UpdateUserEntitlement ----------

func TestUpdateUserEntitlementSetsExpiry(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-premium", nil)
	expires := time.Now().Add(30 * 24 * time.Hour).UTC().Truncate(time.Millisecond)

	err := NewPostgressUserStore(testDB).UpdateUserEntitlement(context.Background(), user.ID, expires.UnixMilli())
	require.NoError(t, err)

	got := readPremium(t, user.ID)
	require.NotNil(t, got)
	assert.True(t, expires.Equal(*got), "stored %v, want %v", got, expires)
}

func TestUpdateUserEntitlementZeroMeansNotPremium(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-premium", nil)
	setPremium(t, user.ID, timePtr(time.Now().Add(24*time.Hour)))

	err := NewPostgressUserStore(testDB).UpdateUserEntitlement(context.Background(), user.ID, 0)
	require.NoError(t, err)

	got := readPremium(t, user.ID)
	require.NotNil(t, got)
	assert.True(t, got.Before(time.Now()), "0 should store a date in the past, got %v", got)
}

func TestUpdateUserEntitlementMissingUser(t *testing.T) {
	resetDB(t)

	err := NewPostgressUserStore(testDB).UpdateUserEntitlement(context.Background(), newID(), time.Now().UnixMilli())

	assert.True(t, errors.Is(err, ErrNoRowsAffected), "got %v", err)
}

// ---------- CheckAndIncrementScan ----------

func TestScanCountsUpToLimitThenBlocks(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-scan", nil)

	for want := 1; want <= scanLimit; want++ {
		got, err := scan(user.ID, scanDay)
		require.NoError(t, err, "scan %d", want)
		assert.Equal(t, want, got)
	}

	_, err := scan(user.ID, scanDay)
	assert.True(t, errors.Is(err, ErrScanLimitReached), "got %v", err)

	count, date := readScanState(t, user.ID)
	assert.Equal(t, scanLimit, count, "a blocked scan must not change the count")
	assert.Equal(t, scanDay, date)
}

func TestScanFirstEverSetsDate(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-scan", nil)

	count, date := readScanState(t, user.ID)
	require.Equal(t, 0, count)
	require.Equal(t, "", date, "new users should start with no scan date")

	got, err := scan(user.ID, scanDay)
	require.NoError(t, err)
	assert.Equal(t, 1, got)

	_, date = readScanState(t, user.ID)
	assert.Equal(t, scanDay, date)
}

func TestScanNewDayResets(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-scan", nil)
	setScanState(t, user.ID, scanLimit, scanPrev) // used everything yesterday

	got, err := scan(user.ID, scanDay)
	require.NoError(t, err)
	assert.Equal(t, 1, got)

	count, date := readScanState(t, user.ID)
	assert.Equal(t, 1, count)
	assert.Equal(t, scanDay, date)
}

func TestScanPremiumIsNeverCounted(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-scan", nil)
	setPremium(t, user.ID, timePtr(time.Now().Add(24*time.Hour)))

	for i := range scanLimit + 3 {
		got, err := scan(user.ID, scanDay)
		require.NoError(t, err, "premium scan %d", i+1)
		assert.Equal(t, 0, got)
	}
}

func TestScanPremiumOverStaleCountIsAllowed(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-scan", nil)
	setScanState(t, user.ID, scanLimit, scanDay) // hit the limit, then bought premium
	setPremium(t, user.ID, timePtr(time.Now().Add(24*time.Hour)))

	got, err := scan(user.ID, scanDay)
	require.NoError(t, err)
	assert.Equal(t, 0, got)
}

func TestScanExpiredPremiumIsCounted(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-scan", nil)
	setPremium(t, user.ID, timePtr(time.Now().Add(-time.Hour)))
	setScanState(t, user.ID, scanLimit, scanDay)

	_, err := scan(user.ID, scanDay)
	assert.True(t, errors.Is(err, ErrScanLimitReached), "got %v", err)
}

func TestScanAfterEntitlementCleared(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-scan", nil)
	s := NewPostgressUserStore(testDB)
	ctx := context.Background()

	require.NoError(t, s.UpdateUserEntitlement(ctx, user.ID, time.Now().Add(time.Hour).UnixMilli()))
	got, err := scan(user.ID, scanDay)
	require.NoError(t, err)
	assert.Equal(t, 0, got, "premium scan should not count")

	require.NoError(t, s.UpdateUserEntitlement(ctx, user.ID, 0)) // refund / expiry
	got, err = scan(user.ID, scanDay)
	require.NoError(t, err)
	assert.Equal(t, 1, got, "after losing premium the user starts counting from the free limit")
}

func TestScanMissingUserReportsLimit(t *testing.T) {
	resetDB(t)

	_, err := scan(newID(), scanDay)

	assert.True(t, errors.Is(err, ErrScanLimitReached), "got %v", err)
}

func TestScanConcurrentRequestsCannotExceedLimit(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-scan", nil)
	setScanState(t, user.ID, scanLimit-1, scanDay) // one scan left

	const workers = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed, blocked := 0, 0
	var unexpected []error

	for range workers {
		wg.Go(func() {
			_, err := scan(user.ID, scanDay)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				allowed++
			case errors.Is(err, ErrScanLimitReached):
				blocked++
			default:
				unexpected = append(unexpected, err)
			}
		})
	}
	wg.Wait()

	require.Empty(t, unexpected)
	assert.Equal(t, 1, allowed, "exactly one request may take the last scan")
	assert.Equal(t, workers-1, blocked)
	count, _ := readScanState(t, user.ID)
	assert.Equal(t, scanLimit, count)
}

// ---------- DecrementScan ----------

func TestDecrementScanGivesScanBack(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-scan", nil)
	setScanState(t, user.ID, 2, scanDay)

	got, err := NewPostgressUserStore(testDB).DecrementScan(context.Background(), user.ID, scanDay)
	require.NoError(t, err)
	assert.Equal(t, 1, got)

	count, _ := readScanState(t, user.ID)
	assert.Equal(t, 1, count)
}

func TestDecrementScanNeverGoesNegative(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-scan", nil)
	setScanState(t, user.ID, 0, scanDay)

	got, err := NewPostgressUserStore(testDB).DecrementScan(context.Background(), user.ID, scanDay)
	require.NoError(t, err)
	assert.Equal(t, 0, got)

	count, _ := readScanState(t, user.ID)
	assert.Equal(t, 0, count)
}

func TestDecrementScanIgnoresOtherDay(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-scan", nil)
	setScanState(t, user.ID, 2, scanDay) // the day already rolled over

	got, err := NewPostgressUserStore(testDB).DecrementScan(context.Background(), user.ID, scanPrev)
	require.NoError(t, err)
	assert.Equal(t, 0, got)

	count, _ := readScanState(t, user.ID)
	assert.Equal(t, 2, count, "a refund for yesterday must not touch today's count")
}

func TestDecrementScanMissingUser(t *testing.T) {
	resetDB(t)

	got, err := NewPostgressUserStore(testDB).DecrementScan(context.Background(), newID(), scanDay)

	require.NoError(t, err)
	assert.Equal(t, 0, got)
}

func TestScanRefundFreesASlotAtLimit(t *testing.T) {
	resetDB(t)
	user := createUser(t, "fb-scan", nil)
	setScanState(t, user.ID, scanLimit, scanDay)
	s := NewPostgressUserStore(testDB)

	_, err := s.DecrementScan(context.Background(), user.ID, scanDay)
	require.NoError(t, err)

	got, err := scan(user.ID, scanDay)
	require.NoError(t, err)
	assert.Equal(t, scanLimit, got)
}

// ---------- CheckScanCount ----------

func TestCheckScanCount(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, userID string)
		want  int
	}{
		{"never scanned", func(t *testing.T, userID string) {}, 0},
		{"scanned today", func(t *testing.T, userID string) { setScanState(t, userID, 2, scanDay) }, 2},
		{"scanned yesterday", func(t *testing.T, userID string) { setScanState(t, userID, 3, scanPrev) }, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resetDB(t)
			user := createUser(t, "fb-scan", nil)
			tc.setup(t, user.ID)

			got, err := NewPostgressUserStore(testDB).CheckScanCount(context.Background(), user.ID, scanDay)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestCheckScanCountMissingUser(t *testing.T) {
	resetDB(t)

	got, err := NewPostgressUserStore(testDB).CheckScanCount(context.Background(), newID(), scanDay)

	require.NoError(t, err)
	assert.Equal(t, 0, got)
}
