package models

type RCList[T any] struct {
	Object   string  `json:"object"`
	Items    []T     `json:"items"`
	NextPage *string `json:"next_page"` // null on the last page
	URL      string  `json:"url"`
}

type RCCustomer struct {
	Object                  string                      `json:"object"`
	ID                      string                      `json:"id"`
	ProjectID               string                      `json:"project_id"`
	FirstSeenAt             int64                       `json:"first_seen_at"`
	LastSeenAt              *int64                      `json:"last_seen_at"`
	LastSeenAppVersion      *string                     `json:"last_seen_app_version"`
	LastSeenCountry         *string                     `json:"last_seen_country"`
	LastSeenPlatform        *string                     `json:"last_seen_platform"`
	LastSeenPlatformVersion *string                     `json:"last_seen_platform_version"`
	ActiveEntitlements      RCList[RCActiveEntitlement] `json:"active_entitlements"`
}

type RCActiveEntitlement struct {
	Object        string `json:"object"`
	EntitlementID string `json:"entitlement_id"`
	ExpiresAt     *int64 `json:"expires_at"` // null = never expires (lifetime purchase)
}

type RCWebhook struct {
	APIVersion string         `json:"api_version"`
	Event      RCWebhookEvent `json:"event"`
}

type RCWebhookEvent struct {
	ID                string   `json:"id"`          // unique event id, for logs / dedupe
	Type              string   `json:"type"`        // INITIAL_PURCHASE, RENEWAL, TEST, TRANSFER, ...
	Environment       string   `json:"environment"` // PRODUCTION or SANDBOX
	AppUserID         string   `json:"app_user_id"`
	OriginalAppUserID string   `json:"original_app_user_id"`
	Aliases           []string `json:"aliases"`

	// Only on TRANSFER events, which have no single user
	TransferredFrom []string `json:"transferred_from"`
	TransferredTo   []string `json:"transferred_to"`
}
