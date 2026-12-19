package service

import (
	"context"
	"errors"
	"fmt"
	"main/internal/apperrors"
	"main/internal/store"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const (
	rcProject     = "proj123"
	rcEntitlement = "entl_premium"
	rcAPIKey      = "sk_test_key"
)

// fakeRevenueCat stands in for the RevenueCat v2 API. It answers every request with status and body,
// and records the last request so tests can check the path and the auth header.
type fakeRevenueCat struct {
	status int
	body   string

	calls   int
	gotPath string
	gotAuth string
}

func (f *fakeRevenueCat) start(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		f.gotPath = r.URL.EscapedPath()
		f.gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(f.status)
		fmt.Fprint(w, f.body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// customerBody builds a v2 customer response with the given active entitlements.
// A nil expiry is sent as JSON null (lifetime purchase).
func customerBody(entitlements map[string]*int64) string {
	items := ""
	for id, exp := range entitlements {
		if items != "" {
			items += ","
		}
		expJSON := "null"
		if exp != nil {
			expJSON = fmt.Sprint(*exp)
		}
		items += fmt.Sprintf(`{"object":"customer.active_entitlement","entitlement_id":%q,"expires_at":%s}`, id, expJSON)
	}
	return fmt.Sprintf(`{"object":"customer","id":"u","project_id":%q,"first_seen_at":1,
		"active_entitlements":{"object":"list","items":[%s],"next_page":null,"url":"/x"}}`, rcProject, items)
}

func ms(v int64) *int64 { return &v }

func newRCService(srv *httptest.Server, repo *mockUserRepo) *RevenueCatService {
	return NewRevenueCatService(srv.URL, rcProject, rcEntitlement, rcAPIKey, repo)
}

func assertKind(t *testing.T, err error, want apperrors.ErrorKind) {
	t.Helper()
	kerr, ok := errors.AsType[*apperrors.KError](err)
	if !ok {
		t.Fatalf("expected a KError of kind %s, got %v", want.Code, err)
	}
	if kerr.Kind.Code != want.Code {
		t.Fatalf("got kind %s, want %s (err: %v)", kerr.Kind.Code, want.Code, err)
	}
}

func TestSyncEntitlementsRequestShape(t *testing.T) {
	rc := &fakeRevenueCat{status: http.StatusOK, body: customerBody(nil)}
	repo := &mockUserRepo{}
	svc := newRCService(rc.start(t), repo)

	if err := svc.SyncEntitlements(context.Background(), "user-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := "/projects/" + rcProject + "/customers/user-1"; rc.gotPath != want {
		t.Errorf("path %q, want %q", rc.gotPath, want)
	}
	if want := "Bearer " + rcAPIKey; rc.gotAuth != want {
		t.Errorf("auth header %q, want %q", rc.gotAuth, want)
	}
}

func TestSyncEntitlementsEscapesUserID(t *testing.T) {
	rc := &fakeRevenueCat{status: http.StatusOK, body: customerBody(nil)}
	svc := newRCService(rc.start(t), &mockUserRepo{})

	if err := svc.SyncEntitlements(context.Background(), "a/b c"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := "/projects/" + rcProject + "/customers/a%2Fb%20c"; rc.gotPath != want {
		t.Errorf("path %q, want %q", rc.gotPath, want)
	}
}

func TestSyncEntitlementsWritesExpiry(t *testing.T) {
	future := time.Now().Add(30 * 24 * time.Hour).UnixMilli()
	lifetimeFloor := time.Now().AddDate(99, 0, 0).UnixMilli()

	tests := []struct {
		name   string
		status int
		body   string
		check  func(t *testing.T, got int64)
	}{
		{"premium with expiry", http.StatusOK, customerBody(map[string]*int64{rcEntitlement: ms(future)}),
			func(t *testing.T, got int64) {
				if got != future {
					t.Errorf("wrote %d, want %d", got, future)
				}
			}},
		{"premium lifetime", http.StatusOK, customerBody(map[string]*int64{rcEntitlement: nil}),
			func(t *testing.T, got int64) {
				if got < lifetimeFloor {
					t.Errorf("lifetime wrote %v, want ~100 years from now", time.UnixMilli(got))
				}
			}},
		{"premium among other entitlements", http.StatusOK,
			customerBody(map[string]*int64{"entl_other": ms(1), rcEntitlement: ms(future)}),
			func(t *testing.T, got int64) {
				if got != future {
					t.Errorf("wrote %d, want %d", got, future)
				}
			}},
		{"no entitlements", http.StatusOK, customerBody(nil),
			func(t *testing.T, got int64) {
				if got != 0 {
					t.Errorf("wrote %d, want 0", got)
				}
			}},
		{"only a different entitlement", http.StatusOK, customerBody(map[string]*int64{"entl_other": ms(future)}),
			func(t *testing.T, got int64) {
				if got != 0 {
					t.Errorf("wrote %d, want 0", got)
				}
			}},
		{"customer unknown to RevenueCat", http.StatusNotFound, `{"type":"resource_missing"}`,
			func(t *testing.T, got int64) {
				if got != 0 {
					t.Errorf("wrote %d, want 0", got)
				}
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rc := &fakeRevenueCat{status: tc.status, body: tc.body}
			repo := &mockUserRepo{}
			svc := newRCService(rc.start(t), repo)

			if err := svc.SyncEntitlements(context.Background(), "user-1"); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(repo.entitlementCalls) != 1 {
				t.Fatalf("store called %d times, want 1", len(repo.entitlementCalls))
			}
			if repo.entitlementCalls[0].userID != "user-1" {
				t.Errorf("store got user %q", repo.entitlementCalls[0].userID)
			}
			tc.check(t, repo.entitlementCalls[0].expiresAt)
		})
	}
}

func TestSyncEntitlementsUpstreamErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   apperrors.ErrorKind
	}{
		{"server error", http.StatusInternalServerError, "", apperrors.BadGateWay},
		{"bad gateway", http.StatusBadGateway, "", apperrors.BadGateWay},
		{"rate limited", http.StatusTooManyRequests, "", apperrors.ServiceUnavailable},
		{"bad api key", http.StatusUnauthorized, "", apperrors.Internal},
		{"forbidden", http.StatusForbidden, "", apperrors.Internal},
		{"other 4xx", http.StatusBadRequest, `{}`, apperrors.Internal},
		{"invalid json", http.StatusOK, `{not json`, apperrors.Internal},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rc := &fakeRevenueCat{status: tc.status, body: tc.body}
			repo := &mockUserRepo{}
			svc := newRCService(rc.start(t), repo)

			err := svc.SyncEntitlements(context.Background(), "user-1")

			assertKind(t, err, tc.want)
			if len(repo.entitlementCalls) != 0 {
				t.Errorf("store must not be written on an upstream error, got %d calls", len(repo.entitlementCalls))
			}
		})
	}
}

func TestSyncEntitlementsNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close() // nothing is listening any more
	repo := &mockUserRepo{}
	svc := NewRevenueCatService(srv.URL, rcProject, rcEntitlement, rcAPIKey, repo)

	err := svc.SyncEntitlements(context.Background(), "user-1")

	assertKind(t, err, apperrors.BadGateWay)
	if len(repo.entitlementCalls) != 0 {
		t.Errorf("store must not be written, got %d calls", len(repo.entitlementCalls))
	}
}

func TestSyncEntitlementsStoreErrors(t *testing.T) {
	t.Run("missing user keeps the sentinel", func(t *testing.T) {
		rc := &fakeRevenueCat{status: http.StatusOK, body: customerBody(nil)}
		repo := &mockUserRepo{entitlementErr: fmt.Errorf("wrapped: %w", store.ErrNoRowsAffected)}
		svc := newRCService(rc.start(t), repo)

		err := svc.SyncEntitlements(context.Background(), "user-1")

		if !errors.Is(err, store.ErrNoRowsAffected) {
			t.Fatalf("want ErrNoRowsAffected, got %v", err)
		}
	})
	t.Run("database failure is retryable", func(t *testing.T) {
		rc := &fakeRevenueCat{status: http.StatusOK, body: customerBody(nil)}
		repo := &mockUserRepo{entitlementErr: errors.New("connection refused")}
		svc := newRCService(rc.start(t), repo)

		err := svc.SyncEntitlements(context.Background(), "user-1")

		assertKind(t, err, apperrors.ServiceUnavailable)
	})
}
