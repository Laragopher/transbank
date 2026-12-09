package transbank

import (
	"errors"

	"go.laravel.com/httpclient"
)

var (
	// ErrTransbank matches every [*Error]. Use [errors.Is].
	ErrTransbank = errors.New("transbank: the call to Transbank failed")

	// ErrClient is the kind of an [*Error] for a 4xx answer other than 422.
	ErrClient = errors.New("transbank: Transbank rejected the request")

	// ErrServer is the kind of an [*Error] for a 5xx answer, a redirect, or a
	// body that is not JSON.
	ErrServer = errors.New("transbank: Transbank answered with an error or an unusable response")

	// ErrNetwork is the kind of an [*Error] when the connection to Transbank
	// failed.
	ErrNetwork = errors.New("transbank: could not connect to Transbank")

	// ErrUnknown is the kind of an [*Error] for any other failure of the call.
	ErrUnknown = errors.New("transbank: an unexpected error occurred when calling Transbank")
)

// The messages of an [*Error], without the "transbank: " prefix.
const (
	messageNetwork  = "could not establish a connection with Transbank"
	messageUnknown  = "an error occurred when communicating with Transbank"
	messageNotJSON  = "the response was not JSON"
	messageRedirect = "the response was a redirection"
)

// Error is a failed call to Transbank. It matches [ErrTransbank] and its Kind
// with [errors.Is], and gives the cause to [errors.Unwrap].
type Error struct {
	// Kind is [ErrClient], [ErrServer], [ErrNetwork] or [ErrUnknown].
	Kind error
	// Message describes the failure, without the "transbank: " prefix.
	Message string
	// Request is the request that failed.
	Request APIRequest
	// Response is the answer of Transbank. It is nil for [ErrNetwork] and
	// [ErrUnknown].
	Response *httpclient.Response
	// Err is the cause, or nil.
	Err error
}

// Error returns the message with the "transbank: " prefix.
func (e *Error) Error() string { return "transbank: " + e.Message }

// Is reports whether target is the Kind of the error or [ErrTransbank].
func (e *Error) Is(target error) bool { return target == e.Kind || target == ErrTransbank }

// Unwrap returns the cause of the error, or nil.
func (e *Error) Unwrap() error { return e.Err }

// newError builds the [*Error] of a failed request.
func newError(kind error, message string, request APIRequest, response *httpclient.Response, cause error) *Error {
	return &Error{Kind: kind, Message: message, Request: request, Response: response, Err: cause}
}
