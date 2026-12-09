package transbank_test

import (
	"errors"
	"testing"

	"go.laravel.com/httpclient"

	"github.com/laragopher/transbank"
)

func TestErrorIsKindAndTransbank(t *testing.T) {
	var err error = &transbank.Error{Kind: transbank.ErrClient, Message: "bad"}

	if !errors.Is(err, transbank.ErrClient) || !errors.Is(err, transbank.ErrTransbank) {
		t.Fatal("error does not match its kind and ErrTransbank")
	}
	if errors.Is(err, transbank.ErrServer) {
		t.Fatal("error matches ErrServer")
	}
	if err.Error() != "transbank: bad" {
		t.Fatalf("Error() = %q", err.Error())
	}
}

func TestErrorUnwrapReturnsCause(t *testing.T) {
	cause := errors.New("boom")
	err := &transbank.Error{Kind: transbank.ErrUnknown, Message: "x", Err: cause}

	if !errors.Is(err, cause) || errors.Unwrap(err) != cause {
		t.Fatal("cause is not unwrapped")
	}
	if errors.Unwrap(&transbank.Error{Kind: transbank.ErrUnknown}) != nil {
		t.Fatal("Unwrap without a cause is not nil")
	}
}

// TestErrorKindsExposeRequestResponseAndCause covers the four ClientExceptionTest tests.
func TestErrorKindsExposeRequestResponseAndCause(t *testing.T) {
	request := transbank.APIRequest{Service: transbank.ServiceOneclick, Action: "commit", Attributes: map[string]any{"a": 1}}
	response := &httpclient.Response{Status: 400, Body: []byte(`{}`)}
	cause := errors.New("cause")

	for name, kind := range map[string]error{
		"client": transbank.ErrClient, "server": transbank.ErrServer,
		"network": transbank.ErrNetwork, "unknown": transbank.ErrUnknown,
	} {
		t.Run(name, func(t *testing.T) {
			var err error = &transbank.Error{Kind: kind, Message: "m", Request: request, Response: response, Err: cause}

			var tbk *transbank.Error
			if !errors.As(err, &tbk) {
				t.Fatal("errors.As failed")
			}
			if tbk.Request.Action != "commit" || tbk.Response != response || tbk.Err != cause || tbk.Message != "m" || !errors.Is(err, kind) {
				t.Fatalf("error = %+v", tbk)
			}
		})
	}
}
