package service

import (
	"context"
	"errors"
	"fmt"
	"main/internal/apperrors"
	"main/internal/llm"
	"main/internal/loggerx"
	"main/internal/middlewares"
	"main/internal/models"
	"main/internal/store"
	"main/internal/utils"
	"time"
)

type LLMService struct {
	Provider  models.LLMProvider
	userStore models.UserRepository
	limit     int
}

func NewLLMService(provider models.LLMProvider, store models.UserRepository, scanLimit int) *LLMService {
	return &LLMService{Provider: provider, userStore: store, limit: scanLimit}
}

func (s *LLMService) AnalyzeFood(ctx context.Context, requestData *models.AnalayzeFoodRequestPayload) (payload *models.MealPayload, scansLeft int, err error) {
	today := time.Now().UTC().Format("2006-01-02")
	userId := middlewares.GetUserID(ctx)
	if requestData.Picture == nil {
		count, err := s.userStore.CheckScanCount(ctx, userId, today)
		if err != nil {
			loggerx.Log(ctx).Warn("error checking scan count", "error", err, "user_id", userId)
		}
		return nil, max(0, s.limit-count), apperrors.New(apperrors.BadRequest, fmt.Errorf("no picture submitted"))
	}
	count, err := s.userStore.CheckAndIncrementScan(ctx, userId, today, s.limit)
	if err != nil {
		if errors.Is(err, store.ErrScanLimitReached) {
			return nil, 0, apperrors.New(apperrors.ScanLimitReached, err)
		}
		if err != nil {
			loggerx.Log(ctx).Warn("error checking scan count", "error", err, "user_id", userId)
		}
		return nil, max(0, s.limit-count), err
	}
	pctx, cancel := context.WithTimeout(ctx, s.Provider.GetTimeoutTime())
	payload, err = s.Provider.AnalyzePicture(pctx, requestData.Picture, requestData.Description, utils.ANALYZEFOODSYSTEMPROMPT)
	cancel()
	if err == nil {
		return payload, max(0, s.limit-count), nil
	}
	decrementCtx, decrementCancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second*4)
	defer decrementCancel()
	decrCount, countErr := s.userStore.DecrementScan(decrementCtx, userId, today)
	if countErr != nil {
		loggerx.Log(ctx).Warn("error decrementing scan count", "error", countErr, "user_id", userId)
	} else {
		count = decrCount
	}

	if errors.Is(err, llm.NoFoodFound) {
		return nil, max(0, s.limit-count), apperrors.New(apperrors.NoFoodFound, err)
	}
	if errors.Is(err, llm.ProviderError) {
		return nil, max(0, s.limit-count), apperrors.New(apperrors.LlmProviderDown, err)
	}

	return nil, max(0, s.limit-count), apperrors.New(apperrors.Internal, err)

}

func (s *LLMService) AnalyzeLabel(ctx context.Context, requestData *models.AnalayzeLabelRequestPayload) (payload *models.LabelPayload, scansLeft int, err error) {
	today := time.Now().UTC().Format("2006-01-02")
	userId := middlewares.GetUserID(ctx)
	if requestData.Picture == nil {
		count, err := s.userStore.CheckScanCount(ctx, userId, today)
		if err != nil {
			loggerx.Log(ctx).Warn("error checking scan count", "error", err, "user_id", userId)
		}
		return nil, max(0, s.limit-count), apperrors.New(apperrors.BadRequest, fmt.Errorf("no picture submitted"))
	}
	count, err := s.userStore.CheckAndIncrementScan(ctx, userId, today, s.limit)
	if err != nil {
		if errors.Is(err, store.ErrScanLimitReached) {
			return nil, 0, apperrors.New(apperrors.ScanLimitReached, err)
		}
		if err != nil {
			loggerx.Log(ctx).Warn("error checking scan count", "error", err, "user_id", userId)
		}
		return nil, max(0, s.limit-count), err
	}
	pctx, cancel := context.WithTimeout(ctx, s.Provider.GetTimeoutTime())
	payload, err = s.Provider.AnalyzeLabel(pctx, requestData.Picture, utils.ANALYZELABELSYSTEMPROMPT)
	cancel()
	if err == nil {
		return payload, max(0, s.limit-count), nil
	}
	decrementCtx, decrementCancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second*4)
	defer decrementCancel()
	decrCount, countErr := s.userStore.DecrementScan(decrementCtx, userId, today)
	if countErr != nil {
		loggerx.Log(ctx).Warn("error decrementing scan count", "error", countErr, "user_id", userId)
	} else {
		count = decrCount
	}
	if errors.Is(err, llm.NoLabelFound) {
		return nil, max(0, s.limit-count), apperrors.New(apperrors.NoLabelFound, err)
	}
	if errors.Is(err, llm.ProviderError) {
		return nil, max(0, s.limit-count), apperrors.New(apperrors.LlmProviderDown, err)

	}

	return nil, max(0, s.limit-count), apperrors.New(apperrors.Internal, err)

}
