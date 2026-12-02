package handlers

import (
	"context"
	"encoding/json"
	"main/internal/llm"
	"main/internal/middlewares"
	"main/internal/models"
	"main/internal/service"
	"main/internal/store"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const handlerScanLimit = 3

// scanRepo fakes the scan methods of the user store.
type scanRepo struct {
	models.UserRepository

	count     int
	err       error
	decrCount int
}

func (r *scanRepo) CheckAndIncrementScan(ctx context.Context, userId, date string, limit int) (int, error) {
	return r.count, r.err
}

func (r *scanRepo) DecrementScan(ctx context.Context, userId, date string) (int, error) {
	return r.decrCount, nil
}

func (r *scanRepo) CheckScanCount(ctx context.Context, userId, date string) (int, error) {
	return r.count, nil
}

type stubLLM struct{ err error }

func (s *stubLLM) AnalyzePicture(ctx context.Context, picture []byte, description, systemPrompt string) (*models.MealPayload, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &models.MealPayload{FoodName: "apple", Cal: 95}, nil
}

func (s *stubLLM) AnalyzeLabel(ctx context.Context, picture []byte, systemPrompt string) (*models.LabelPayload, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &models.LabelPayload{Units: "g", BaseQuantity: 100}, nil
}

func (s *stubLLM) GetTimeoutTime() time.Duration { return 5 * time.Second }
func (s *stubLLM) GetName() *string             { n := "stub"; return &n }

type analyzeRoute struct {
	path    string
	handler func(h *LLMHandler) HandlerFunc
}

var analyzeRoutes = map[string]analyzeRoute{
	"food":  {"/api/v1/analyze/food", func(h *LLMHandler) HandlerFunc { return h.AnalyzeFoodHandler }},
	"label": {"/api/v1/analyze/label", func(h *LLMHandler) HandlerFunc { return h.AnalyzeLabelHandler }},
}

func postAnalyze(t *testing.T, route analyzeRoute, repo *scanRepo, provider *stubLLM) *httptest.ResponseRecorder {
	t.Helper()
	svc := service.NewLLMService(provider, repo, handlerScanLimit)
	h := NewLLMHandler(*svc)

	body, _ := json.Marshal(map[string]any{"picture": []byte{0xff, 0xd8}, "description": "lunch"})
	req := httptest.NewRequest(http.MethodPost, route.path, strings.NewReader(string(body)))
	req = req.WithContext(context.WithValue(req.Context(), middlewares.UserIDKey, userA))
	rec := httptest.NewRecorder()
	Handle(route.handler(h))(rec, req)
	return rec
}

func TestAnalyzeReturnsScansRemaining(t *testing.T) {
	for name, route := range analyzeRoutes {
		t.Run(name, func(t *testing.T) {
			rec := postAnalyze(t, route, &scanRepo{count: 1}, &stubLLM{})

			if rec.Code != http.StatusOK {
				t.Fatalf("status %d, want 200: %s", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("X-Scans-Remaining"); got != "2" {
				t.Errorf("X-Scans-Remaining %q, want 2", got)
			}
		})
	}
}

func TestAnalyzeLimitReachedResponse(t *testing.T) {
	for name, route := range analyzeRoutes {
		t.Run(name, func(t *testing.T) {
			rec := postAnalyze(t, route, &scanRepo{err: store.ErrScanLimitReached}, &stubLLM{})

			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("status %d, want 429", rec.Code)
			}
			if code := errorCode(t, rec); code != "ERR_SCAN_LIMIT_REACHED" {
				t.Errorf("code %q, want ERR_SCAN_LIMIT_REACHED", code)
			}
			if got := rec.Header().Get("X-Scans-Remaining"); got != "0" {
				t.Errorf("X-Scans-Remaining %q, want 0", got)
			}
		})
	}
}

func TestAnalyzeFailureStillReportsScansRemaining(t *testing.T) {
	for name, route := range analyzeRoutes {
		t.Run(name, func(t *testing.T) {
			// Third scan of the day fails, the refund brings the count back to 2.
			rec := postAnalyze(t, route, &scanRepo{count: 3, decrCount: 2}, &stubLLM{err: llm.ProviderError})

			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("status %d, want 503", rec.Code)
			}
			if got := rec.Header().Get("X-Scans-Remaining"); got != "1" {
				t.Errorf("X-Scans-Remaining %q, want 1 after the refund", got)
			}
		})
	}
}
