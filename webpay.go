package transbank

import (
	"context"
	"net/http"

	"go.laravel.com/event"
	"go.laravel.com/httpclient"
)

// webpayPath is the base path of the Webpay Plus REST API.
const webpayPath = "rswebpaytransaction/api/webpay/" + APIVersion + "/"

// decode decodes the JSON body of res into T. A body that does not match T is
// an [*Error] of kind [ErrServer], because Transbank sent an unusable answer.
func decode[T any](request APIRequest, res *httpclient.Response) (T, error) {
	value, err := res.JSON[T]()
	if err != nil {
		return value, newError(ErrServer, messageNotJSON, request, res, err)
	}

	return value, nil
}

// rawBody decodes the body of res into a plain map for the debug log. A body
// that is not a JSON object gives a nil map, because the log is not worth a
// failure.
func rawBody(res *httpclient.Response) map[string]any {
	raw, _ := res.JSON[map[string]any]()

	return raw
}

// WebpayCreate creates a Webpay Plus transaction for the buy order and the
// amount in Chilean pesos. The returned [Response] holds the token and the
// Transbank URL the browser must be sent to, with the answer to returnURL
// when the payment ends.
//
// It dispatches [TransactionCreating] before the call, and a listener error
// stops the call. It dispatches [TransactionCreated] after it. The ctx must
// carry the application.
func WebpayCreate(ctx context.Context, buyOrder string, amount int64, returnURL string) (*Response, error) {
	request := APIRequest{Service: ServiceWebpay, Action: "create", Attributes: map[string]any{
		"buy_order":  buyOrder,
		"amount":     amount,
		"session_id": "no-session-id",
		"return_url": returnURL,
	}}

	logRequest(ctx, logCreatingTransaction, request)
	if err := event.Dispatch(ctx, TransactionCreating{Request: request}); err != nil {
		return nil, err
	}

	res, err := send(ctx, request, http.MethodPost, webpayPath+"transactions", false)
	if err != nil {
		return nil, err
	}

	body, err := decode[struct {
		Token string `json:"token"`
		URL   string `json:"url"`
	}](request, res)
	if err != nil {
		return nil, err
	}

	response := Response{Token: body.Token, URL: body.URL, TokenName: WebpayTokenName}
	logResponse(ctx, request, rawBody(res), "")

	if err := event.Dispatch(ctx, TransactionCreated{Request: request, Response: response}); err != nil {
		return nil, err
	}

	return &response, nil
}

// WebpayCommit confirms the transaction of the token after the customer
// returned from Webpay. It dispatches [TransactionCompleted]. The ctx must
// carry the application.
func WebpayCommit(ctx context.Context, token string) (*Transaction, error) {
	request := APIRequest{Service: ServiceWebpay, Action: "commit"}
	logRequest(ctx, logCommittingTransaction, request, "token", token)

	return completed(ctx, request, http.MethodPut, "transactions/{token}", token)
}

// WebpayStatus retrieves the transaction of the token. It dispatches no event.
// The ctx must carry the application.
func WebpayStatus(ctx context.Context, token string) (*Transaction, error) {
	request := APIRequest{Service: ServiceWebpay, Action: "status"}
	logRequest(ctx, logRetrievingStatus, request, "token", token)

	return webpayTransaction(ctx, request, http.MethodGet, "transactions/{token}", token)
}

// WebpayRefund refunds or nullifies the amount of the transaction of the
// token. It dispatches [TransactionCompleted], and never retries the call.
// Check [Transaction.IsSuccessful] on the result. The ctx must carry the
// application.
func WebpayRefund(ctx context.Context, token string, amount int64) (*Transaction, error) {
	request := APIRequest{Service: ServiceWebpay, Action: "refund", Attributes: map[string]any{"amount": amount}}
	logRequest(ctx, logRefundingTransaction, request, "token", token)

	return completed(ctx, request, http.MethodPost, "transactions/{token}/refunds", token)
}

// WebpayCapture captures the amount of a deferred transaction, given the
// buy order and the authorization code it was authorized with. It dispatches
// [TransactionCompleted], and never retries the call. The ctx must carry the
// application.
func WebpayCapture(ctx context.Context, token, buyOrder, authorizationCode string, amount int64) (*Transaction, error) {
	request := APIRequest{Service: ServiceWebpay, Action: "capture", Attributes: map[string]any{
		"buy_order":          buyOrder,
		"authorization_code": authorizationCode,
		"capture_amount":     amount,
	}}
	logRequest(ctx, logCapturingTransaction, request, "token", token)

	return completed(ctx, request, http.MethodPut, "transactions/{token}/capture", token)
}

// completed calls Webpay like [webpayTransaction] and dispatches
// [TransactionCompleted] with the result.
func completed(ctx context.Context, request APIRequest, method, endpoint, token string) (*Transaction, error) {
	transaction, err := webpayTransaction(ctx, request, method, endpoint, token)
	if err != nil {
		return nil, err
	}

	if err := event.Dispatch(ctx, TransactionCompleted{Request: request, Transaction: *transaction}); err != nil {
		return nil, err
	}

	return transaction, nil
}

// webpayTransaction calls a Webpay endpoint whose path holds the {token}
// placeholder, decodes the answer into a [Transaction] and logs it with the
// raw token.
func webpayTransaction(ctx context.Context, request APIRequest, method, endpoint, token string) (*Transaction, error) {
	res, err := send(ctx, request, method, webpayPath+endpoint, false, "token", token)
	if err != nil {
		return nil, err
	}

	transaction, err := decode[Transaction](request, res)
	if err != nil {
		return nil, err
	}
	transaction.Service, transaction.Action = request.Service, request.Action
	logResponse(ctx, request, rawBody(res), token)

	return &transaction, nil
}
