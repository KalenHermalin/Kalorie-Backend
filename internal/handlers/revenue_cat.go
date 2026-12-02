package handlers

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"main/internal/apperrors"
	"main/internal/loggerx"
	"main/internal/middlewares"
	"main/internal/models"
	"main/internal/service"
	"main/internal/store"
	"main/internal/utils"
	"net/http"
	"sync"
	"time"
	"uuid"
)

type RevenueCatHandler struct {
	revenueCatService *service.RevenueCatService
	secret            string
	userRateLimitMap  RefreshThrottle
}

func NewRevenueCatHandler(rs *service.RevenueCatService, rsSecret string) *RevenueCatHandler {
	return &RevenueCatHandler{revenueCatService: rs, secret: rsSecret, userRateLimitMap: RefreshThrottle{limits: make(map[string]time.Time)}}
}

func (rh *RevenueCatHandler) RevenueCatWebhook(writer http.ResponseWriter, request *http.Request) error {
	secret := request.Header.Get("Authorization")
	if subtle.ConstantTimeCompare([]byte(secret), []byte(rh.secret)) != 1 {
		return apperrors.New(apperrors.Unauthorized, fmt.Errorf("invalid authorization"))
	}
	webhook := &models.RCWebhook{}
	err := utils.DecodePayload(request.Body, webhook)
	if err != nil {
		return apperrors.New(apperrors.BadRequest, err)
	}

	if webhook.Event.Type == "TEST" {
		writer.WriteHeader(http.StatusOK)
		return nil
	}

	if webhook.Event.Type == "TRANSFER" {
		for _, id := range webhook.Event.TransferredFrom {
			userUUID, err := uuid.Parse(id)
			if err != nil {
				loggerx.Log(request.Context()).Warn("revenue cat gave invalid uuid", "app_user_id", id)
				continue
			}
			err = rh.revenueCatService.SyncEntitlements(request.Context(), userUUID.String())
			if _, ok := errors.AsType[*apperrors.KError](err); ok {
				return err
			}
		}
		for _, id := range webhook.Event.TransferredTo {
			userUUID, err := uuid.Parse(id)
			if err != nil {
				loggerx.Log(request.Context()).Warn("revenue cat gave invalid uuid", "app_user_id", id)
				continue
			}
			err = rh.revenueCatService.SyncEntitlements(request.Context(), userUUID.String())
			if _, ok := errors.AsType[*apperrors.KError](err); ok {
				return err
			}
		}
		writer.WriteHeader(http.StatusOK)
		return nil

	}
	userId := webhook.Event.AppUserID
	userUUID, err := uuid.Parse(userId)
	if err != nil {
		loggerx.Log(request.Context()).Warn("revenue cat gave invalid uuid", "app_user_id", userId)
		writer.WriteHeader(http.StatusOK)
		return nil
	}
	err = rh.revenueCatService.SyncEntitlements(request.Context(), userUUID.String())
	if err == nil {
		writer.WriteHeader(http.StatusOK)
		return nil
	}
	if _, ok := errors.AsType[*apperrors.KError](err); ok {
		return err
	} else {
		// No user exists, so webhook technically succeeded
		loggerx.Log(request.Context()).Warn("revenue cat gave user that doesnt exist", "app_user_id", userId)

		writer.WriteHeader(http.StatusOK)
		return nil
	}
}

type RefreshThrottle struct {
	mu     sync.Mutex
	limits map[string]time.Time
}

func (c *RefreshThrottle) Set(userId string) {
	c.mu.Lock()
	defer c.mu.Unlock() // Ensures unlock happens even if a panic occurs
	c.limits[userId] = time.Now()
}

func (c *RefreshThrottle) Get(userId string) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.limits[userId]
}

func (rh *RevenueCatHandler) RefreshEntitlements(writer http.ResponseWriter, request *http.Request) error {
	userId := middlewares.GetUserID(request.Context())

	if time.Since(rh.userRateLimitMap.Get(userId)) <= time.Second*30 {
		writer.WriteHeader(http.StatusNoContent)
		return nil
	}

	err := rh.revenueCatService.SyncEntitlements(request.Context(), userId)
	if err != nil {
		if errors.Is(err, store.ErrNoRowsAffected) {
			return apperrors.New(apperrors.SessionOver, err)
		}
		return err
	}

	rh.userRateLimitMap.Set(userId)
	writer.WriteHeader(http.StatusNoContent)
	return nil

}
