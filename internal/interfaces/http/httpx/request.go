package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/apperror"
)

// MaxBodyBytes bounds every JSON request body.
const MaxBodyBytes = 1 << 20

// Decode strictly decodes a JSON body into dst: unknown fields, trailing data and
// oversized bodies are rejected with INVALID_ARGUMENT. An empty body is an error
// unless optional is true.
func Decode(w http.ResponseWriter, r *http.Request, dst any, optional bool) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			if optional {
				return nil
			}
			return apperror.Invalid("body", "request body is required")
		}
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return apperror.Invalid("body", "request body is too large")
		}
		return apperror.Invalid("body", fmt.Sprintf("invalid JSON body: %v", err))
	}
	if dec.More() {
		return apperror.Invalid("body", "request body must contain a single JSON object")
	}
	return nil
}

// Page reads ?limit=&offset= pagination parameters.
func Page(r *http.Request) (port.PageRequest, error) {
	q := r.URL.Query()
	limit, err := optionalInt(q.Get("limit"), "limit")
	if err != nil {
		return port.PageRequest{}, err
	}
	offset, err := optionalInt(q.Get("offset"), "offset")
	if err != nil {
		return port.PageRequest{}, err
	}
	if limit > port.MaxPageLimit {
		return port.PageRequest{}, apperror.Invalid("limit", fmt.Sprintf("limit must be at most %d", port.MaxPageLimit))
	}
	return port.PageRequest{Limit: limit, Offset: offset}.Normalize(), nil
}

func optionalInt(raw, field string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, apperror.Invalid(field, field+" must be a non-negative integer")
	}
	return n, nil
}
