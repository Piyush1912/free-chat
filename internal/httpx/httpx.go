// Package httpx holds the HTTP boundary helpers: decoding untrusted request
// bodies and encoding responses/errors. Handlers never touch encoding/json
// or status codes for errors directly.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/v3danth/free-chat/internal/apperr"
)

const maxJSONBody = 1 << 20 // 1 MiB

var statusByKind = map[apperr.Kind]int{
	apperr.Invalid:      http.StatusBadRequest,
	apperr.Unauthorized: http.StatusUnauthorized,
	apperr.Forbidden:    http.StatusForbidden,
	apperr.NotFound:     http.StatusNotFound,
	apperr.Conflict:     http.StatusConflict,
	apperr.TooLarge:     http.StatusRequestEntityTooLarge,
	apperr.Unsupported:  http.StatusUnsupportedMediaType,
	apperr.RateLimited:  http.StatusTooManyRequests,
	apperr.Gone:         http.StatusGone,
}

var errBadBody = apperr.New(apperr.Invalid, "invalid request body")

// DecodeJSON reads a size-limited JSON body into T.
func DecodeJSON[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var v T
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBody)).Decode(&v); err != nil {
		return v, errBadBody
	}
	return v, nil
}

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("encode response", "err", err)
	}
}

// Error writes {"error": msg}. Client-safe errors keep their message;
// anything else is logged and reported as a generic 500.
func Error(w http.ResponseWriter, err error) {
	if e, ok := apperr.As(err); ok {
		JSON(w, statusByKind[e.Kind], errorBody{e.Msg})
		return
	}
	// A client that hung up cancels its request; that is not the server's
	// fault, and under load thousands of them buried the real errors.
	if !errors.Is(err, context.Canceled) {
		slog.Error("internal error", "err", err)
	}
	JSON(w, http.StatusInternalServerError, errorBody{"internal server error"})
}

type errorBody struct {
	Error string `json:"error"`
}

var errBadID = apperr.New(apperr.Invalid, "invalid id")

// PathID is the {id} path value as a positive number, so every handler
// that names a row in its path refuses a bad one the same way.
func PathID(r *http.Request) (uint64, error) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if err != nil || id == 0 {
		return 0, errBadID
	}
	return id, nil
}
