// Package apperr defines the client-safe error vocabulary shared by every
// boundary (HTTP and WebSocket). Domain code returns *Error for anything a
// client caused; any other error is treated as internal and never leaked.
package apperr

import "errors"

type Kind uint8

const (
	Invalid Kind = iota + 1
	Unauthorized
	Forbidden
	NotFound
	Conflict
	TooLarge
	Unsupported
	RateLimited
	// Gone is something that existed and never will again, such as a
	// view-once image already opened.
	Gone
	// Paused is a feature staff switched off for a while, such as new
	// accounts during a spam wave (internal/switches).
	Paused
)

type Error struct {
	Kind Kind
	Msg  string
	// Code names the error for a client that must react to it, not just
	// show it (the sign-in card asks for a two-step code). Usually empty.
	Code string
}

func (e *Error) Error() string { return e.Msg }

func New(kind Kind, msg string) *Error { return &Error{Kind: kind, Msg: msg} }

// NewCoded is New with a Code the client can match on.
func NewCoded(kind Kind, code, msg string) *Error { return &Error{Kind: kind, Msg: msg, Code: code} }

// As extracts a client-safe error, reporting false for internal errors.
func As(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
