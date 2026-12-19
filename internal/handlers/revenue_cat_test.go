package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"main/internal/middlewares"
	"main/internal/models"
	"main/internal/service"
	"main/internal/store"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
)

const (
	webhookSecret = "whsec_test"
	rcEntitlement = "entl_premium"
)

// premiumRepo fakes the user store for the RevenueCat endpoints. Writes are recorded per user,
// and missing lists users the store should report as deleted (ErrNoRowsAffected).
type premiumRepo struct {
	models.UserRepository

	mu      sync.Mutex
	writes  map[string]int64
	missing map[string]bool
}

func newPremiumRepo(missing ...string) *premiumRepo {
	r := &premiumRepo{writes: map[string]int64{}, missing: map[string]bool{}}
	for _, id := range missing {
		r.missing[id] = true
	}
	return r
}

func (r *premiumRepo) UpdateUserEntitlement(ctx context.Context, userId string, expiresAt int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.missing[userId] {
		return fmt.Errorf("user %s: %w", userId, store.ErrNoRowsAffected)
	}
	r.writes[userId] = expiresAt
	return nil
}

func (r *premiumRepo) written() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]string, 0, len(r.writes))
	for id := range r.writes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// fakeRC stands in for the RevenueCat API: every customer has premium until premiumUntil,
// unless status is set to an error code.
type fakeRC struct {
	mu           sync.Mutex
	status       int
	premiumUntil int64
	customers    []string
}

func (f *fakeRC) start(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		parts := strings.Split(r.URL.Path, "/")
		f.customers = append(f.customers, parts[len(parts)-1])
		if f.status != 0 && f.status != http.StatusOK {
			w.WriteHeader(f.status)
			return
		}
		fmt.Fprintf(w, `{"object":"customer","active_entitlements":{"object":"list","items":[
			{"object":"customer.active_entitlement","entitlement_id":%q,"expires_at":%d}]}}`, rcEntitlement, f.premiumUntil)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (f *fakeRC) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.customers)
}

func newRCHandler(t *testing.T, rc *fakeRC, repo *premiumRepo) *RevenueCatHandler {
	t.Helper()
	svc := service.NewRevenueCatService(rc.start(t).URL, "proj", rcEntitlement, "sk_test", repo)
	return NewRevenueCatHandler(svc, webhookSecret)
}

func postWebhook(h *RevenueCatHandler, auth string, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/revenuecat", strings.NewReader(body))
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	Handle(h.RevenueCatWebhook)(rec, req)
	return rec
}

func event(eventType, appUserID string) string {
	return fmt.Sprintf(`{"api_version":"1.0","event":{"id":"evt_1","type":%q,"environment":"PRODUCTION","app_user_id":%q}}`,
		eventType, appUserID)
}

func transferEvent(from, to []string) string {
	f, _ := json.Marshal(from)
	t, _ := json.Marshal(to)
	return fmt.Sprintf(`{"api_version":"1.0","event":{"id":"evt_2","type":"TRANSFER","environment":"PRODUCTION",
		"transferred_from":%s,"transferred_to":%s}}`, f, t)
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body errorResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("could not decode error body: %v", err)
	}
	return body.Code
}

const (
	userA = "0b6f3c9e-6a52-4d8e-9d43-0f1c2b3a4d5e"
	userB = "7d1e2f3a-4b5c-4d6e-8f90-a1b2c3d4e5f6"
)

// ---------- Webhook ----------

func TestWebhookRejectsBadSecret(t *testing.T) {
	tests := []struct {
		name string
		auth string
	}{
		{"missing header", ""},
		{"wrong secret", "nope"},
		{"bearer prefix", "Bearer " + webhookSecret},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rc := &fakeRC{premiumUntil: 1}
			repo := newPremiumRepo()
			h := newRCHandler(t, rc, repo)

			rec := postWebhook(h, tc.auth, event("INITIAL_PURCHASE", userA))

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status %d, want 401", rec.Code)
			}
			if rc.calls() != 0 || len(repo.written()) != 0 {
				t.Errorf("an unauthorised request must not reach RevenueCat or the store")
			}
		})
	}
}

func TestWebhookInvalidJSON(t *testing.T) {
	rc := &fakeRC{}
	h := newRCHandler(t, rc, newPremiumRepo())

	rec := postWebhook(h, webhookSecret, `{not json`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}

func TestWebhookTestEventIsAcknowledged(t *testing.T) {
	rc := &fakeRC{premiumUntil: 1}
	repo := newPremiumRepo()
	h := newRCHandler(t, rc, repo)

	rec := postWebhook(h, webhookSecret, event("TEST", "$RCAnonymousID:abc"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	if rc.calls() != 0 {
		t.Errorf("a TEST event must not call RevenueCat")
	}
}

func TestWebhookSyncsUser(t *testing.T) {
	for _, eventType := range []string{"INITIAL_PURCHASE", "RENEWAL", "CANCELLATION", "EXPIRATION", "BILLING_ISSUE", "PRODUCT_CHANGE"} {
		t.Run(eventType, func(t *testing.T) {
			rc := &fakeRC{premiumUntil: 1_900_000_000_000}
			repo := newPremiumRepo()
			h := newRCHandler(t, rc, repo)

			rec := postWebhook(h, webhookSecret, event(eventType, userA))

			if rec.Code != http.StatusOK {
				t.Fatalf("status %d, want 200", rec.Code)
			}
			if got := repo.written(); len(got) != 1 || got[0] != userA {
				t.Fatalf("store writes %v, want [%s]", got, userA)
			}
			if repo.writes[userA] != rc.premiumUntil {
				t.Errorf("wrote %d, want %d", repo.writes[userA], rc.premiumUntil)
			}
		})
	}
}

func TestWebhookNonUUIDUserIsAcknowledged(t *testing.T) {
	for _, id := range []string{"$RCAnonymousID:8069238d6049ce87cc529853916d624c", "", "1234567890"} {
		t.Run(id, func(t *testing.T) {
			rc := &fakeRC{premiumUntil: 1}
			h := newRCHandler(t, rc, newPremiumRepo())

			rec := postWebhook(h, webhookSecret, event("INITIAL_PURCHASE", id))

			if rec.Code != http.StatusOK {
				t.Fatalf("status %d, want 200 so RevenueCat stops retrying", rec.Code)
			}
			if rc.calls() != 0 {
				t.Errorf("a non-UUID user must not call RevenueCat")
			}
		})
	}
}

func TestWebhookDeletedUserIsAcknowledged(t *testing.T) {
	rc := &fakeRC{premiumUntil: 1}
	h := newRCHandler(t, rc, newPremiumRepo(userA))

	rec := postWebhook(h, webhookSecret, event("RENEWAL", userA))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200 so RevenueCat stops retrying", rec.Code)
	}
}

func TestWebhookUpstreamErrorIsRetried(t *testing.T) {
	tests := []struct {
		name     string
		rcStatus int
		want     int
	}{
		{"RevenueCat down", http.StatusInternalServerError, http.StatusBadGateway},
		{"rate limited", http.StatusTooManyRequests, http.StatusServiceUnavailable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rc := &fakeRC{status: tc.rcStatus}
			h := newRCHandler(t, rc, newPremiumRepo())

			rec := postWebhook(h, webhookSecret, event("RENEWAL", userA))

			if rec.Code != tc.want {
				t.Fatalf("status %d, want %d so RevenueCat retries", rec.Code, tc.want)
			}
		})
	}
}

func TestWebhookTransferSyncsBothUsers(t *testing.T) {
	rc := &fakeRC{premiumUntil: 1_900_000_000_000}
	repo := newPremiumRepo()
	h := newRCHandler(t, rc, repo)

	rec := postWebhook(h, webhookSecret, transferEvent([]string{userA, "$RCAnonymousID:old"}, []string{userB}))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	want := []string{userA, userB}
	sort.Strings(want)
	if got := repo.written(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("synced %v, want %v (non-UUID ids skipped)", got, want)
	}
}

func TestWebhookTransferContinuesPastDeletedUser(t *testing.T) {
	rc := &fakeRC{premiumUntil: 1}
	repo := newPremiumRepo(userA) // the old owner deleted their account
	h := newRCHandler(t, rc, repo)

	rec := postWebhook(h, webhookSecret, transferEvent([]string{userA}, []string{userB}))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	if got := repo.written(); len(got) != 1 || got[0] != userB {
		t.Errorf("synced %v, want [%s]: the new owner must still get premium", got, userB)
	}
}

func TestWebhookTransferUpstreamErrorIsRetried(t *testing.T) {
	rc := &fakeRC{status: http.StatusInternalServerError}
	h := newRCHandler(t, rc, newPremiumRepo())

	rec := postWebhook(h, webhookSecret, transferEvent([]string{userA}, []string{userB}))

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status %d, want 502 so RevenueCat retries", rec.Code)
	}
}

// ---------- Refresh ----------

func postRefresh(h *RevenueCatHandler, userID string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/refresh/me", nil)
	req = req.WithContext(context.WithValue(req.Context(), middlewares.UserIDKey, userID))
	rec := httptest.NewRecorder()
	Handle(h.RefreshEntitlements)(rec, req)
	return rec
}

func TestRefreshSyncsUser(t *testing.T) {
	rc := &fakeRC{premiumUntil: 1_900_000_000_000}
	repo := newPremiumRepo()
	h := newRCHandler(t, rc, repo)

	rec := postRefresh(h, userA)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", rec.Code)
	}
	if repo.writes[userA] != rc.premiumUntil {
		t.Errorf("wrote %d, want %d", repo.writes[userA], rc.premiumUntil)
	}
}

func TestRefreshIsThrottledPerUser(t *testing.T) {
	rc := &fakeRC{premiumUntil: 1}
	h := newRCHandler(t, rc, newPremiumRepo())

	first := postRefresh(h, userA)
	second := postRefresh(h, userA)
	other := postRefresh(h, userB)

	if first.Code != http.StatusNoContent || second.Code != http.StatusNoContent || other.Code != http.StatusNoContent {
		t.Fatalf("statuses %d/%d/%d, want 204 for all", first.Code, second.Code, other.Code)
	}
	if rc.calls() != 2 {
		t.Errorf("RevenueCat called %d times, want 2 (second refresh for user A throttled, user B separate)", rc.calls())
	}
}

func TestRefreshFailureIsNotThrottled(t *testing.T) {
	rc := &fakeRC{status: http.StatusInternalServerError}
	h := newRCHandler(t, rc, newPremiumRepo())

	first := postRefresh(h, userA)
	if first.Code != http.StatusBadGateway {
		t.Fatalf("status %d, want 502", first.Code)
	}

	rc.mu.Lock()
	rc.status = http.StatusOK
	rc.premiumUntil = 1
	rc.mu.Unlock()

	second := postRefresh(h, userA)
	if second.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", second.Code)
	}
	if rc.calls() != 2 {
		t.Errorf("RevenueCat called %d times, want 2: a failed refresh must not start the throttle", rc.calls())
	}
}

func TestRefreshDeletedUserMustSignInAgain(t *testing.T) {
	rc := &fakeRC{premiumUntil: 1}
	h := newRCHandler(t, rc, newPremiumRepo(userA))

	rec := postRefresh(h, userA)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", rec.Code)
	}
	if code := errorCode(t, rec); code != "ERR_SESSION_OVER" {
		t.Errorf("code %q, want ERR_SESSION_OVER", code)
	}
}
