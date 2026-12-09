package transbank

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/web"
)

// ErrNoToken is returned when a [ReturnRequest] has to commit but the request
// carries no Transbank token, or is an error request.
var ErrNoToken = errors.New("transbank: the request has no Transbank token")

// ErrInvalidReturn matches every [*ReturnError].
var ErrInvalidReturn = errors.New("transbank: the Transbank return request is invalid")

// tokenLength is the length of a Transbank token.
const tokenLength = 64

// tokenKeys are the token inputs in order of precedence. [tokenFrom] reads
// them, so [ReturnRequest] and [Protect] never disagree on which one wins.
var tokenKeys = []string{"token_ws", "TOKEN_WS", "token", "TBK_TOKEN"}

// paymentTokenKeys are the token inputs of a payment that was not aborted: the
// first three of [tokenKeys].
var paymentTokenKeys = tokenKeys[:3]

// tokenFrom returns the Transbank token of the request: the first non-empty
// of token_ws, TOKEN_WS, token and TBK_TOKEN, from the query or the form.
func tokenFrom(r *web.Request) (string, bool) {
	for _, key := range tokenKeys {
		if value := r.FormValue(key); value != "" {
			return value, true
		}
	}

	return "", false
}

// ReturnRequest reads the request Transbank sends the customer back with and
// commits the transaction at most once. Build it with [NewReturnRequest].
// It is meant for one request and is not safe for concurrent use.
type ReturnRequest struct {
	request   *web.Request
	committed *Transaction
}

// NewReturnRequest wraps the request of a return handler.
func NewReturnRequest(r *web.Request) *ReturnRequest {
	return &ReturnRequest{request: r}
}

// has reports whether the input key has a non-empty value.
func (q *ReturnRequest) has(key string) bool {
	return q.request.FormValue(key) != ""
}

// hasTokenOtherThan reports whether the request has TBK_TOKEN or a payment
// token input different from key.
func (q *ReturnRequest) hasTokenOtherThan(key string) bool {
	return q.has("TBK_TOKEN") ||
		slices.ContainsFunc(paymentTokenKeys, func(other string) bool { return other != key && q.has(other) })
}

// Token returns the token of the request, with the precedence token_ws,
// TOKEN_WS, token and TBK_TOKEN. The boolean is false when there is none.
func (q *ReturnRequest) Token() (string, bool) {
	return tokenFrom(q.request)
}

// IsError reports whether the customer aborted the payment: the request has
// TBK_TOKEN, or none of token_ws, TOKEN_WS and token.
func (q *ReturnRequest) IsError() bool {
	return q.has("TBK_TOKEN") || !slices.ContainsFunc(paymentTokenKeys, q.has)
}

// Transaction commits the transaction with [WebpayCommit] the first time and
// returns the same value afterwards, without a second call. It returns
// [ErrNoToken] when the request is an error request or has no token.
func (q *ReturnRequest) Transaction() (*Transaction, error) {
	if q.committed != nil {
		return q.committed, nil
	}
	token, err := q.committableToken()
	if err != nil {
		return nil, err
	}
	transaction, err := WebpayCommit(q.request, token)
	if err != nil {
		return nil, err
	}
	q.committed = transaction

	return transaction, nil
}

// committableToken returns the token to commit, or [ErrNoToken] for an error
// request.
func (q *ReturnRequest) committableToken() (string, error) {
	token, ok := q.Token()
	if q.IsError() || !ok {
		return "", ErrNoToken
	}

	return token, nil
}

// CommitWhen commits only when cond is true. It returns nil, nil when it does
// not commit and nothing was committed before.
func (q *ReturnRequest) CommitWhen(cond bool) (*Transaction, error) {
	if !cond {
		return q.committed, nil
	}

	return q.Transaction()
}

// CommitUnless commits only when cond is false.
func (q *ReturnRequest) CommitUnless(cond bool) (*Transaction, error) {
	return q.CommitWhen(!cond)
}

// CommitWhenFunc asks Transbank for the status of the transaction with
// [WebpayStatus], and commits only when fn returns true for it.
func (q *ReturnRequest) CommitWhenFunc(fn func(status *Transaction) bool) (*Transaction, error) {
	token, err := q.committableToken()
	if err != nil {
		return nil, err
	}
	status, err := WebpayStatus(q.request, token)
	if err != nil {
		return nil, err
	}

	return q.CommitWhen(fn(status))
}

// CommitUnlessFunc commits only when fn returns false for the status of the
// transaction.
func (q *ReturnRequest) CommitUnlessFunc(fn func(status *Transaction) bool) (*Transaction, error) {
	return q.CommitWhenFunc(func(status *Transaction) bool { return !fn(status) })
}

// IsSuccessful reports whether the request is not an error and the committed
// transaction is successful. An error request never commits.
func (q *ReturnRequest) IsSuccessful() (bool, error) {
	if q.IsError() {
		return false, nil
	}
	transaction, err := q.Transaction()
	if err != nil {
		return false, err
	}

	return transaction.IsSuccessful(), nil
}

// BuyOrder returns the buy order of the payment. An error request has no
// transaction, so it returns the TBK_ORDEN_COMPRA input. Any other request
// returns the buy order of the committed transaction and never the client
// input, so a forged TBK_ORDEN_COMPRA changes nothing.
func (q *ReturnRequest) BuyOrder() (string, error) {
	if q.IsError() {
		return q.request.FormValue("TBK_ORDEN_COMPRA"), nil
	}
	transaction, err := q.Transaction()
	if err != nil {
		return "", err
	}

	return transaction.BuyOrder, nil
}

// ReturnError is the error of [ReturnRequest.Validate].
type ReturnError struct {
	// Fields maps each failing input to its rule: "required" or "size:64".
	Fields map[string]string
}

// Error lists the failing fields in alphabetical order.
func (e *ReturnError) Error() string {
	fields := make([]string, 0, len(e.Fields))
	for field, rule := range e.Fields {
		fields = append(fields, field+" ("+rule+")")
	}
	slices.Sort(fields)

	return fmt.Sprintf("transbank: the Transbank return request is invalid: %s", strings.Join(fields, ", "))
}

// Is reports whether target is [ErrInvalidReturn].
func (e *ReturnError) Is(target error) bool {
	return target == ErrInvalidReturn
}

// Validate checks the inputs of the return request: TBK_TOKEN and
// TBK_ORDEN_COMPRA require each other, each of token_ws, TOKEN_WS and token is
// required when none of the other tokens is present, and every token has 64
// characters. It returns nil or a [*ReturnError].
func (q *ReturnRequest) Validate() error {
	fields := map[string]string{}
	require := func(key string, required bool) {
		value := q.request.FormValue(key)
		switch {
		case value == "" && required:
			fields[key] = "required"
		case value != "" && len(value) != tokenLength && key != "TBK_ORDEN_COMPRA":
			fields[key] = fmt.Sprintf("size:%d", tokenLength)
		}
	}

	require("TBK_TOKEN", q.has("TBK_ORDEN_COMPRA"))
	require("TBK_ORDEN_COMPRA", q.has("TBK_TOKEN"))
	for _, key := range paymentTokenKeys {
		require(key, !q.hasTokenOtherThan(key))
	}
	if len(fields) == 0 {
		return nil
	}

	return &ReturnError{Fields: fields}
}
