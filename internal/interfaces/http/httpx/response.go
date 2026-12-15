// Package httpx holds the HTTP conventions shared by every handler package:
// JSON responses, the error envelope, strict request decoding and pagination.
package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/apperror"

	"github.com/go-chi/chi/v5/middleware"
)

// ErrorBody is the error envelope returned by every endpoint.
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail describes one error.
type ErrorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Field     string `json:"field,omitempty"`
	RequestID string `json:"requestId,omitempty"`
}

// PageMeta describes the window of a list response.
type PageMeta struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
	Total  int `json:"total"`
}

// ListBody is the envelope of every list response.
type ListBody[T any] struct {
	Items []T      `json:"items"`
	Page  PageMeta `json:"page"`
}

var statusByCode = map[apperror.Code]int{
	apperror.CodeInvalidArgument:  http.StatusBadRequest,
	apperror.CodeNotFound:         http.StatusNotFound,
	apperror.CodeConflict:         http.StatusConflict,
	apperror.CodeUnauthenticated:  http.StatusUnauthorized,
	apperror.CodePermissionDenied: http.StatusForbidden,
	apperror.CodeUnavailable:      http.StatusServiceUnavailable,
}

// JSON writes payload with the given status.
func JSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload != nil {
		_ = json.NewEncoder(w).Encode(payload)
	}
}

// List writes a paginated list, converting each item with toDTO.
func List[T, D any](w http.ResponseWriter, page port.Page[T], toDTO func(T) D) {
	items := make([]D, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, toDTO(item))
	}
	JSON(w, http.StatusOK, ListBody[D]{
		Items: items,
		Page:  PageMeta{Limit: page.Limit, Offset: page.Offset, Total: page.Total},
	})
}

// Error writes err using the error envelope. Classified errors expose their
// message; anything else becomes a generic 500 and is logged with its cause.
func Error(w http.ResponseWriter, r *http.Request, err error) {
	requestID := middleware.GetReqID(r.Context())
	appErr, ok := apperror.As(err)
	status, mapped := statusByCode[apperror.CodeOf(err)]
	if !ok || !mapped {
		slog.ErrorContext(r.Context(), "unhandled error", "method", r.Method, "path", r.URL.Path, "requestId", requestID, "error", err)
		JSON(w, http.StatusInternalServerError, ErrorBody{Error: ErrorDetail{
			Code: string(apperror.CodeInternal), Message: "internal server error", RequestID: requestID,
		}})
		return
	}
	if status >= http.StatusInternalServerError {
		slog.WarnContext(r.Context(), "dependency unavailable", "path", r.URL.Path, "requestId", requestID, "error", err)
	}
	JSON(w, status, ErrorBody{Error: ErrorDetail{
		Code: string(appErr.Code), Message: appErr.Message, Field: appErr.Field, RequestID: requestID,
	}})
}
