package transbank

import (
	"context"
	"net/http"

	"go.laravel.com/event"
)

// oneclickPath is the base path of the Oneclick Mall REST API.
const oneclickPath = "rswebpaytransaction/api/oneclick/" + APIVersion + "/"

// OneclickRegister starts the registration of a card for the username and the
// email. The returned [Response] holds the token and the Transbank URL the
// browser must be sent to, with the answer to responseURL when the
// registration ends.
//
// It dispatches [RegistrationStarting] before the call, and a listener error
// stops the call. It dispatches [RegistrationStarted] after it. The ctx must
// carry the application.
func OneclickRegister(ctx context.Context, username, email, responseURL string) (*Response, error) {
	request := APIRequest{Service: ServiceOneclick, Action: "register", Attributes: map[string]any{
		"username":     username,
		"email":        email,
		"response_url": responseURL,
	}}

	logRequest(ctx, logCreatingRegistration, request)
	if err := event.Dispatch(ctx, RegistrationStarting{Request: request}); err != nil {
		return nil, err
	}

	res, err := send(ctx, request, http.MethodPost, oneclickPath+"inscriptions", false)
	if err != nil {
		return nil, err
	}

	body, err := decode[struct {
		Token     string `json:"token"`
		URLWebpay string `json:"url_webpay"`
	}](request, res)
	if err != nil {
		return nil, err
	}

	response := Response{Token: body.Token, URL: body.URLWebpay, TokenName: OneclickTokenName}
	logResponse(ctx, request, rawBody(res), "")

	if err := event.Dispatch(ctx, RegistrationStarted{Request: request, Response: response}); err != nil {
		return nil, err
	}

	return &response, nil
}

// OneclickConfirm finishes the registration of the token the customer came
// back with, and returns the registered card. The TBKUser of the result is the
// value to keep for later charges. It dispatches [RegistrationFinishing] and
// [RegistrationFinished]. The ctx must carry the application.
func OneclickConfirm(ctx context.Context, tbkUser string) (*Transaction, error) {
	request := APIRequest{Service: ServiceOneclick, Action: "confirm"}

	logRequest(ctx, logFinishingRegistration, request, "tbk_user", maskTbkUser(tbkUser))
	if err := event.Dispatch(ctx, RegistrationFinishing{Request: request}); err != nil {
		return nil, err
	}

	res, err := send(ctx, request, http.MethodPut, oneclickPath+"inscriptions/{tbk_user}", false, "tbk_user", tbkUser)
	if err != nil {
		return nil, err
	}

	transaction, err := decode[Transaction](request, res)
	if err != nil {
		return nil, err
	}
	transaction.Service, transaction.Action = request.Service, request.Action
	logResponse(ctx, request, rawBody(res), maskTbkUser(tbkUser))

	if err := event.Dispatch(ctx, RegistrationFinished{Request: request, Transaction: transaction}); err != nil {
		return nil, err
	}

	return &transaction, nil
}

// OneclickDelete deletes the registration of the user. Transbank answers with
// an empty body, which is accepted. It dispatches [RegistrationDeleting] and
// [RegistrationDeleted]. The ctx must carry the application.
func OneclickDelete(ctx context.Context, tbkUser, username string) error {
	request := APIRequest{Service: ServiceOneclick, Action: "delete", Attributes: map[string]any{
		"tbk_user": tbkUser,
		"username": username,
	}}

	logRequest(ctx, logDeletingRegistration, request)
	if err := event.Dispatch(ctx, RegistrationDeleting{Request: request}); err != nil {
		return err
	}

	res, err := send(ctx, request, http.MethodDelete, oneclickPath+"inscriptions", true)
	if err != nil {
		return err
	}
	logResponse(ctx, request, rawBody(res), maskTbkUser(tbkUser))

	return event.Dispatch(ctx, RegistrationDeleted{Request: request})
}

// OneclickCommit charges the registered card of the user with the details, one
// per child commerce. Check [TransactionDetailed.IsAllSuccessful] on the
// result. It dispatches [TransactionDetailedCharging] and
// [TransactionDetailedCharged]. The ctx must carry the application.
func OneclickCommit(ctx context.Context, tbkUser, username, buyOrder string, details []Detail) (*TransactionDetailed, error) {
	bodies := make([]map[string]any, len(details))
	for i, detail := range details {
		bodies[i] = detail.Map()
	}
	request := APIRequest{Service: ServiceOneclick, Action: "commit", Attributes: map[string]any{
		"tbk_user":  tbkUser,
		"username":  username,
		"buy_order": buyOrder,
		"details":   bodies,
	}}

	logRequest(ctx, logCommittingTransaction, request, "tbk_user", maskTbkUser(tbkUser))
	if err := event.Dispatch(ctx, TransactionDetailedCharging{Request: request}); err != nil {
		return nil, err
	}

	transaction, err := oneclickDetailed(ctx, request, http.MethodPost, "transactions", maskTbkUser(tbkUser))
	if err != nil {
		return nil, err
	}

	if err := event.Dispatch(ctx, TransactionDetailedCharged{Request: request, Transaction: *transaction}); err != nil {
		return nil, err
	}

	return transaction, nil
}

// OneclickStatus retrieves the Oneclick transaction of the buy order. It
// dispatches [TransactionDetailedRetrieving] and
// [TransactionDetailedRetrieved]. The ctx must carry the application.
func OneclickStatus(ctx context.Context, buyOrder string) (*TransactionDetailed, error) {
	request := APIRequest{Service: ServiceOneclick, Action: "status"}

	logRequest(ctx, logRetrievingStatus, request, "buy_order", buyOrder)
	if err := event.Dispatch(ctx, TransactionDetailedRetrieving{Request: request, BuyOrder: buyOrder}); err != nil {
		return nil, err
	}

	transaction, err := oneclickDetailed(ctx, request, http.MethodGet, "transactions/{buy_order}", "", "buy_order", buyOrder)
	if err != nil {
		return nil, err
	}

	if err := event.Dispatch(ctx, TransactionDetailedRetrieved{Request: request, Transaction: *transaction}); err != nil {
		return nil, err
	}

	return transaction, nil
}

// OneclickRefund refunds the amount of one detail of the Oneclick transaction
// of the buy order, given the child commerce code and the buy order of the
// detail. The call is never retried. It dispatches
// [TransactionDetailedRefunding] and [TransactionDetailedRefunded]. The ctx
// must carry the application.
func OneclickRefund(ctx context.Context, buyOrder, commerceCode, detailBuyOrder string, amount int64) (*TransactionDetailed, error) {
	request := APIRequest{Service: ServiceOneclick, Action: "refund", Attributes: map[string]any{
		"buy_order":        buyOrder,
		"commerce_code":    commerceCode,
		"detail_buy_order": detailBuyOrder,
		"amount":           amount,
	}}

	logRequest(ctx, logRefundingTransaction, request, "buy_order", buyOrder)
	if err := event.Dispatch(ctx, TransactionDetailedRefunding{Request: request}); err != nil {
		return nil, err
	}

	transaction, err := oneclickDetailed(ctx, request, http.MethodPost, "transactions/{buy_order}/refunds", "", "buy_order", buyOrder)
	if err != nil {
		return nil, err
	}

	if err := event.Dispatch(ctx, TransactionDetailedRefunded{Request: request, Transaction: *transaction}); err != nil {
		return nil, err
	}

	return transaction, nil
}

// OneclickCapture captures the amount of a deferred Oneclick transaction,
// given the child commerce code and the authorization code. The call is never
// retried. It dispatches [TransactionDetailedCapturing] and
// [TransactionDetailedCaptured]. The ctx must carry the application.
func OneclickCapture(ctx context.Context, buyOrder, commerceCode, authorizationCode string, amount int64) (*TransactionDetailed, error) {
	request := APIRequest{Service: ServiceOneclick, Action: "capture", Attributes: map[string]any{
		"commerce_code":      commerceCode,
		"buy_order":          buyOrder,
		"capture_amount":     amount,
		"authorization_code": authorizationCode,
	}}

	logRequest(ctx, logCapturingTransaction, request, "buy_order", buyOrder)
	if err := event.Dispatch(ctx, TransactionDetailedCapturing{Request: request}); err != nil {
		return nil, err
	}

	transaction, err := oneclickDetailed(ctx, request, http.MethodPut, "transactions/capture", "")
	if err != nil {
		return nil, err
	}

	if err := event.Dispatch(ctx, TransactionDetailedCaptured{Request: request, Transaction: *transaction}); err != nil {
		return nil, err
	}

	return transaction, nil
}

// oneclickDetailed calls a Oneclick transactions endpoint, decodes the answer
// into a [TransactionDetailed] whose details carry the service and action, and
// logs the response with the token, which must already be masked.
func oneclickDetailed(ctx context.Context, request APIRequest, method, endpoint, token string, params ...string) (*TransactionDetailed, error) {
	res, err := send(ctx, request, method, oneclickPath+endpoint, false, params...)
	if err != nil {
		return nil, err
	}

	transaction, err := decode[TransactionDetailed](request, res)
	if err != nil {
		return nil, err
	}
	transaction.Service, transaction.Action = request.Service, request.Action
	for i := range transaction.Details {
		transaction.Details[i].Service, transaction.Details[i].Action = request.Service, request.Action
	}
	logResponse(ctx, request, rawBody(res), token)

	return &transaction, nil
}
