package handlers

import (
	"errors"
	"main/internal/apperrors"
	"main/internal/store"
	"main/internal/utils"
	"net/http"
)

// WaitlistHandler handles public launch-waitlist signups submitted from the
// statically hosted marketing site.
type WaitlistHandler struct {
	remindStore store.RemindMeRepo
}

func NewWaitlistHandler(remindStore store.RemindMeRepo) *WaitlistHandler {
	return &WaitlistHandler{remindStore: remindStore}
}

type remindMeRequestPayload struct {
	Email string `json:"email"`
}

func (wh *WaitlistHandler) RemindMe(writer http.ResponseWriter, request *http.Request) error {
	var requestData remindMeRequestPayload
	if err := utils.DecodePayload(request.Body, &requestData); err != nil {
		// Bad Request because all we did was decode it and got an error meaning invalid JSON
		return apperrors.New(apperrors.BadRequest, err)
	}

	err := wh.remindStore.Remind_user(request.Context(), requestData.Email)
	if err != nil {
		if errors.Is(err, store.ErrEmailExists) {
			return apperrors.New(apperrors.Conflict, err)
		}
		return err
	}

	writer.WriteHeader(http.StatusOK)
	return nil
}
