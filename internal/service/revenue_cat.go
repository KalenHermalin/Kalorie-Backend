package service

import (
	"context"
	"errors"
	"fmt"
	"main/internal/apperrors"
	"main/internal/models"
	"main/internal/store"
	"main/internal/utils"
	"net/http"
	"net/url"
	"time"
)

type RevenueCatService struct {
	baseURL              string
	client               *http.Client
	projectID            string
	premiumEntitlementId string
	userStore            models.UserRepository
	apiKey               string
}

// https://api.revenuecat.com/v2
func NewRevenueCatService(baseURL, projectId, entitlmentId, apiKey string, userStore models.UserRepository) *RevenueCatService {
	return &RevenueCatService{baseURL: baseURL, projectID: projectId, premiumEntitlementId: entitlmentId, userStore: userStore, apiKey: apiKey, client: &http.Client{Timeout: time.Second * 5}}
}

func (rs *RevenueCatService) SyncEntitlements(ctx context.Context, userId string) error {
	customerInfo := &models.RCCustomer{}
	escapedUserId := url.PathEscape(userId)
	customerAPI := fmt.Sprintf("/projects/%s/customers/%s", rs.projectID, escapedUserId)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rs.baseURL+customerAPI, nil)
	if err != nil {
		return apperrors.New(apperrors.Internal, err)
	}
	request.Header.Set("Authorization", fmt.Sprintf("Bearer %s", rs.apiKey))
	resp, err := rs.client.Do(request)
	if err != nil {
		return apperrors.New(apperrors.BadGateWay, fmt.Errorf("revenuecat get customer %s: %w", userId, err))
	}
	body := resp.Body
	defer body.Close()
	if resp.StatusCode >= 500 {
		// Bad Gateway
		return apperrors.New(apperrors.BadGateWay, fmt.Errorf("revenuecat status %d", resp.StatusCode))
	}
	if resp.StatusCode == 429 {
		return apperrors.New(apperrors.ServiceUnavailable, fmt.Errorf("revenuecat status %d", resp.StatusCode))
	}
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return apperrors.New(apperrors.Internal, fmt.Errorf("revenuecat status %d", resp.StatusCode))
	}

	if resp.StatusCode != 404 {
		err = utils.DecodePayload(body, customerInfo)
		if err != nil {
			return apperrors.New(apperrors.Internal, err) // Gets turned into a 500
		}
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != 404 {
		return apperrors.New(apperrors.Internal, fmt.Errorf("revenuecat status %d", resp.StatusCode))
	}
	var expires_at int64 = 0
	for _, entitlment := range customerInfo.ActiveEntitlements.Items {
		if entitlment.EntitlementID == rs.premiumEntitlementId {
			// Has entitlement update db with new expires at
			if entitlment.ExpiresAt == nil {
				expires_at = time.Now().AddDate(100, 0, 0).UnixMilli()
			} else {
				expires_at = *entitlment.ExpiresAt
			}

		}

	}
	err = rs.userStore.UpdateUserEntitlement(ctx, userId, expires_at)
	if err != nil {
		if errors.Is(err, store.ErrNoRowsAffected) { // User no longer exist, session over
			// return 200 (what revenuecat expects when it shouldnt retry)
			return err
		} else {
			return apperrors.New(apperrors.ServiceUnavailable, err)
		}
	}
	return nil

}
