package service

import (
	"context"
	"sync"

	"main/internal/models"
)

// mockUserRepo fakes the premium and scan methods of the user store and records how they were called.
// It embeds the interface so it satisfies models.UserRepository; calling any other method panics,
// which is what we want if a service starts using something these tests don't expect.
type mockUserRepo struct {
	models.UserRepository

	mu sync.Mutex

	// UpdateUserEntitlement
	entitlementErr   error
	entitlementCalls []entitlementCall

	// CheckAndIncrementScan
	scanCount    int
	scanErr      error
	scanCalls    int
	scanGotDate  string
	scanGotLimit int
	scanGotUser  string

	// DecrementScan
	decrCount   int
	decrErr     error
	decrCalls   int
	decrGotDate string
	decrCtxErr  error // ctx.Err() at the moment DecrementScan was called

	// CheckScanCount
	checkCount int
	checkErr   error
	checkCalls int
}

type entitlementCall struct {
	userID    string
	expiresAt int64
}

func (m *mockUserRepo) UpdateUserEntitlement(ctx context.Context, userId string, expiresAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entitlementCalls = append(m.entitlementCalls, entitlementCall{userId, expiresAt})
	return m.entitlementErr
}

func (m *mockUserRepo) CheckAndIncrementScan(ctx context.Context, userId, date string, limit int) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scanCalls++
	m.scanGotUser = userId
	m.scanGotDate = date
	m.scanGotLimit = limit
	return m.scanCount, m.scanErr
}

func (m *mockUserRepo) DecrementScan(ctx context.Context, userId, date string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.decrCalls++
	m.decrGotDate = date
	m.decrCtxErr = ctx.Err()
	return m.decrCount, m.decrErr
}

func (m *mockUserRepo) CheckScanCount(ctx context.Context, userId, date string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.checkCalls++
	return m.checkCount, m.checkErr
}
