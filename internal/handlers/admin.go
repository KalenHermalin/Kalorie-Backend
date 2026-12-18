package handlers

import (
	"encoding/json"
	"errors"
	"main/internal/apperrors"
	"main/internal/models"
	"main/internal/service"
	"main/internal/utils"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

type AdminHandler struct {
	es service.ExerciseService
}

func NewAdminHandler(exerciseService service.ExerciseService) *AdminHandler {
	return &AdminHandler{es: exerciseService}
}

func (ah *AdminHandler) GetExercises(writer http.ResponseWriter, request *http.Request) error {
	limitStr := request.URL.Query().Get("limit")
	limit := 0
	if limitStr != "" {
		parsedLimit, err := strconv.Atoi(limitStr)
		if err != nil {
			// Return a 400 error if they passed something like ?limit=abc
			return apperrors.NewBadRequestWithFields(err, apperrors.FieldError{Field: "limit", Problem: "invalid limit parameter"})
		}
		if parsedLimit != 0 {
			limit = parsedLimit
		}
	}

	exercises, err := ah.es.GetExercises(request.Context(), limit)
	if err != nil {
		return err
	}
	writer.Header().Set("Content-Type", "application/json")
	json.NewEncoder(writer).Encode(exercises)
	return nil
}

func (ah *AdminHandler) CreateExercise(writer http.ResponseWriter, request *http.Request) error {

	var requestExercise *models.AdminExercise
	err := utils.DecodePayload(request.Body, &requestExercise)
	if err != nil {
		return apperrors.NewBadRequestWithFields(err, apperrors.FieldError{Field: "body", Problem: "malformed request body"})
	}
	if requestExercise == nil {
		return apperrors.NewBadRequestWithFields(errors.New("no requedt body given"), apperrors.FieldError{Field: "body", Problem: "No request body found"})
	}

	created, err := ah.es.CreateExercise(request.Context(), requestExercise)
	if err != nil {
		return err
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusCreated)
	json.NewEncoder(writer).Encode(created)
	return nil
}

func (ah *AdminHandler) UpdateExercise(writer http.ResponseWriter, request *http.Request) error {
	id := chi.URLParam(request, "id")
	if id == "" {
		return apperrors.NewBadRequestWithFields(errors.New("no id given"), apperrors.FieldError{Field: "id", Problem: "no id given"})
	}
	var requestExercise *models.AdminExercise
	err := utils.DecodePayload(request.Body, &requestExercise)
	if err != nil {
		return apperrors.NewBadRequestWithFields(err, apperrors.FieldError{Field: "body", Problem: "malformed request body"})
	}
	if requestExercise == nil {
		return apperrors.NewBadRequestWithFields(errors.New("no request body given"), apperrors.FieldError{Field: "body", Problem: "No request body found"})
	}
	requestExercise.ID = id
	created, err := ah.es.UpdateExercise(request.Context(), requestExercise)
	if err != nil {
		return err
	}
	writer.Header().Set("Content-Type", "application/json")
	json.NewEncoder(writer).Encode(created)
	return nil
}
