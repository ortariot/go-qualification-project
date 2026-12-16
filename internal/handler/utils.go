package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"

	"advanced-blog-management-system/internal/errors/apperrors"
)

const defaultPaginationLimit = 10

type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func WriteJSON(w http.ResponseWriter, data any, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func WriteError(w http.ResponseWriter, message string, statusCode int) {
	WriteJSON(w, ErrorResponse{Error: http.StatusText(statusCode), Message: message}, statusCode)
}

func HandleServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, apperrors.ErrUserAlreadyExists):
		WriteError(w, err.Error(), http.StatusConflict)
	case errors.Is(err, apperrors.ErrInvalidCredentials), errors.Is(err, apperrors.ErrUnauthorized):
		WriteError(w, err.Error(), http.StatusUnauthorized)
	case errors.Is(err, apperrors.ErrForbidden):
		WriteError(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, apperrors.ErrUserNotFound),
		errors.Is(err, apperrors.ErrPostNotFound),
		errors.Is(err, apperrors.ErrCommentNotFound):
		WriteError(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, apperrors.ErrInvalidPostID), errors.Is(err, apperrors.ErrInvalidContent):
		WriteError(w, err.Error(), http.StatusBadRequest)
	case isValidationError(err):
		WriteError(w, "request validation failed", http.StatusBadRequest)
	default:
		log.Printf("internal error: %v", err)
		WriteError(w, "internal server error", http.StatusInternalServerError)
	}
}

func isValidationError(err error) bool {
	var valErrs validator.ValidationErrors
	return errors.As(err, &valErrs)
}

func parsePagination(query url.Values) (limit, offset int, err error) {
	limit = defaultPaginationLimit
	if s := query.Get("limit"); s != "" {
		limit, err = strconv.Atoi(s)
		if err != nil {
			return 0, 0, fmt.Errorf("limit must be an integer")
		}
	}
	if s := query.Get("offset"); s != "" {
		offset, err = strconv.Atoi(s)
		if err != nil {
			return 0, 0, fmt.Errorf("offset must be an integer")
		}
	}
	return limit, offset, nil
}

func postIDFromURL(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || id <= 0 {
		WriteError(w, "invalid post id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}
