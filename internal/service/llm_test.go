package service

import (
	"context"
	"errors"
	"fmt"
	"main/internal/apperrors"
	"main/internal/llm"
	"main/internal/middlewares"
	"main/internal/models"
	"main/internal/store"
	"testing"
	"time"
)

const testScanLimit = 3

// mockLLM fakes the LLM provider. onCall runs inside the provider call, so a test can,
// for example, cancel the request context while the "model" is working.
type mockLLM struct {
	meal  *models.MealPayload
	label *models.LabelPayload
	err   error

	onCall func()
	calls  int
}

func (m *mockLLM) AnalyzePicture(ctx context.Context, picture []byte, description, systemPrompt string) (*models.MealPayload, error) {
	m.calls++
	if m.onCall != nil {
		m.onCall()
	}
	return m.meal, m.err
}

func (m *mockLLM) AnalyzeLabel(ctx context.Context, picture []byte, systemPrompt string) (*models.LabelPayload, error) {
	m.calls++
	if m.onCall != nil {
		m.onCall()
	}
	return m.label, m.err
}

func (m *mockLLM) GetTimeoutTime() time.Duration { return 5 * time.Second }
func (m *mockLLM) GetName() *string             { n := "mock"; return &n }

func userCtx(userID string) context.Context {
	return context.WithValue(context.Background(), middlewares.UserIDKey, userID)
}

// scanCase runs one analyze call. kind picks AnalyzeFood or AnalyzeLabel so every scan-limit
// rule is checked on both endpoints.
type analyzeFn func(svc *LLMService, ctx context.Context, picture []byte) (left int, err error)

var analyzeKinds = map[string]analyzeFn{
	"food": func(svc *LLMService, ctx context.Context, picture []byte) (int, error) {
		_, left, err := svc.AnalyzeFood(ctx, &models.AnalayzeFoodRequestPayload{Picture: picture, Description: "lunch"})
		return left, err
	},
	"label": func(svc *LLMService, ctx context.Context, picture []byte) (int, error) {
		_, left, err := svc.AnalyzeLabel(ctx, &models.AnalayzeLabelRequestPayload{Picture: picture})
		return left, err
	},
}

// notFoundErr is the "nothing in the picture" error for each endpoint, with the kind it should map to.
var notFoundErrs = map[string]struct {
	err  error
	kind apperrors.ErrorKind
}{
	"food":  {llm.NoFoodFound, apperrors.NoFoodFound},
	"label": {llm.NoLabelFound, apperrors.NoLabelFound},
}

func newLLMService(provider *mockLLM, repo *mockUserRepo) *LLMService {
	return NewLLMService(provider, repo, testScanLimit)
}

var picture = []byte{0xff, 0xd8, 0xff}

func TestAnalyzeSuccessCountsScan(t *testing.T) {
	for kind, analyze := range analyzeKinds {
		t.Run(kind, func(t *testing.T) {
			repo := &mockUserRepo{scanCount: 1}
			provider := &mockLLM{meal: &models.MealPayload{FoodName: "apple"}, label: &models.LabelPayload{Units: "g"}}
			svc := newLLMService(provider, repo)

			left, err := analyze(svc, userCtx("user-1"), picture)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if left != testScanLimit-1 {
				t.Errorf("scans left %d, want %d", left, testScanLimit-1)
			}
			if repo.scanGotUser != "user-1" || repo.scanGotLimit != testScanLimit {
				t.Errorf("store got user %q limit %d", repo.scanGotUser, repo.scanGotLimit)
			}
			if today := time.Now().UTC().Format("2006-01-02"); repo.scanGotDate != today {
				t.Errorf("store got date %q, want today in UTC %q", repo.scanGotDate, today)
			}
			if repo.decrCalls != 0 {
				t.Errorf("a successful scan must not be refunded")
			}
		})
	}
}

func TestAnalyzePremiumReportsFullLimit(t *testing.T) {
	for kind, analyze := range analyzeKinds {
		t.Run(kind, func(t *testing.T) {
			repo := &mockUserRepo{scanCount: 0} // premium users are never counted
			svc := newLLMService(&mockLLM{meal: &models.MealPayload{}, label: &models.LabelPayload{}}, repo)

			left, err := analyze(svc, userCtx("user-1"), picture)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if left != testScanLimit {
				t.Errorf("scans left %d, want %d", left, testScanLimit)
			}
		})
	}
}

func TestAnalyzeLimitReached(t *testing.T) {
	for kind, analyze := range analyzeKinds {
		t.Run(kind, func(t *testing.T) {
			// The store returns 0 alongside ErrScanLimitReached.
			repo := &mockUserRepo{scanCount: 0, scanErr: store.ErrScanLimitReached}
			provider := &mockLLM{}
			svc := newLLMService(provider, repo)

			left, err := analyze(svc, userCtx("user-1"), picture)

			assertKind(t, err, apperrors.ScanLimitReached)
			if left != 0 {
				t.Errorf("scans left %d, want 0 when the limit is reached", left)
			}
			if provider.calls != 0 {
				t.Errorf("the LLM must not be called once the limit is reached")
			}
			if repo.decrCalls != 0 {
				t.Errorf("nothing was counted, so nothing should be refunded")
			}
		})
	}
}

func TestAnalyzeStoreFailureSkipsLLM(t *testing.T) {
	for kind, analyze := range analyzeKinds {
		t.Run(kind, func(t *testing.T) {
			dbErr := errors.New("connection refused")
			repo := &mockUserRepo{scanErr: dbErr}
			provider := &mockLLM{}
			svc := newLLMService(provider, repo)

			_, err := analyze(svc, userCtx("user-1"), picture)

			if !errors.Is(err, dbErr) {
				t.Fatalf("want the store error, got %v", err)
			}
			if provider.calls != 0 {
				t.Errorf("the LLM must not be called when the scan could not be counted")
			}
		})
	}
}

func TestAnalyzeNoPicture(t *testing.T) {
	for kind, analyze := range analyzeKinds {
		t.Run(kind, func(t *testing.T) {
			repo := &mockUserRepo{checkCount: 2}
			provider := &mockLLM{}
			svc := newLLMService(provider, repo)

			left, err := analyze(svc, userCtx("user-1"), nil)

			assertKind(t, err, apperrors.BadRequest)
			if repo.scanCalls != 0 {
				t.Errorf("a request without a picture must not use a scan")
			}
			if provider.calls != 0 {
				t.Errorf("the LLM must not be called without a picture")
			}
			if left != testScanLimit-2 {
				t.Errorf("scans left %d, want %d", left, testScanLimit-2)
			}
		})
	}
}

func TestAnalyzeFailureRefundsScan(t *testing.T) {
	for kind, analyze := range analyzeKinds {
		cases := []struct {
			name string
			err  error
			want apperrors.ErrorKind
		}{
			{"nothing found", notFoundErrs[kind].err, notFoundErrs[kind].kind},
			{"provider down", fmt.Errorf("gemini 503: %w", llm.ProviderError), apperrors.LlmProviderDown},
			{"unexpected", errors.New("boom"), apperrors.Internal},
		}
		for _, tc := range cases {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				repo := &mockUserRepo{scanCount: 3, decrCount: 2}
				svc := newLLMService(&mockLLM{err: tc.err}, repo)

				left, err := analyze(svc, userCtx("user-1"), picture)

				assertKind(t, err, tc.want)
				if repo.decrCalls != 1 {
					t.Fatalf("refund called %d times, want 1", repo.decrCalls)
				}
				if repo.decrGotDate != repo.scanGotDate {
					t.Errorf("refund date %q must match the scan date %q", repo.decrGotDate, repo.scanGotDate)
				}
				if left != testScanLimit-2 {
					t.Errorf("scans left %d, want %d after the refund", left, testScanLimit-2)
				}
			})
		}
	}
}

func TestAnalyzeRefundFailureKeepsOriginalCount(t *testing.T) {
	for kind, analyze := range analyzeKinds {
		t.Run(kind, func(t *testing.T) {
			repo := &mockUserRepo{scanCount: 3, decrErr: errors.New("db down")}
			svc := newLLMService(&mockLLM{err: llm.ProviderError}, repo)

			left, err := analyze(svc, userCtx("user-1"), picture)

			assertKind(t, err, apperrors.LlmProviderDown) // the LLM error, not the refund error
			if left != 0 {
				t.Errorf("scans left %d, want 0 (refund failed, count still 3)", left)
			}
		})
	}
}

func TestAnalyzeRefundSurvivesCancelledRequest(t *testing.T) {
	for kind, analyze := range analyzeKinds {
		t.Run(kind, func(t *testing.T) {
			ctx, cancel := context.WithCancel(userCtx("user-1"))
			defer cancel()
			repo := &mockUserRepo{scanCount: 1}
			// The client disconnects while the model is working.
			provider := &mockLLM{err: llm.ProviderError, onCall: cancel}
			svc := newLLMService(provider, repo)

			_, _ = analyze(svc, ctx, picture)

			if repo.decrCalls != 1 {
				t.Fatalf("refund called %d times, want 1", repo.decrCalls)
			}
			if repo.decrCtxErr != nil {
				t.Errorf("refund ran with a cancelled context (%v); it would never reach the database", repo.decrCtxErr)
			}
		})
	}
}
