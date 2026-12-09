package transbank_test

import (
	"strings"
	"testing"

	"go.laravel.com/eventtest"
	"go.laravel.com/httpclienttest"

	"github.com/laragopher/transbank"
)

const (
	oneclickBase = "https://webpay3gint.transbank.cl/rswebpaytransaction/api/oneclick/v1.3/"
	tbkUser      = "b6bd6ba3-e718-4107-9386-d2b099a8dd42"
)

var commitDetailBody = map[string]any{
	"buy_order":        "test_buy_order",
	"card_detail":      map[string]any{"card_number": 6623},
	"accounting_date":  "0324",
	"transaction_date": "2021-01-24T22:16:48.562Z",
	"details": []any{map[string]any{
		"amount": 10000, "status": "AUTHORIZED", "authorization_code": "1213", "payment_type_code": "VN",
		"response_code": 0, "installments_number": 0, "commerce_code": transbank.OneclickIntegrationChildKey, "buy_order": "child-test_buy_order",
	}},
}

func TestOneclickRegister(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.JSON(map[string]any{"token": createToken, "url_webpay": "https://webpay3g.transbank.cl/webpayserver/bp_inscription.cgi"}))
	events := eventtest.New(client)
	logs := captureLogs(t)

	response, err := transbank.OneclickRegister(client.Context(), "test-username", "test@email.com", "http://app.com/return")
	if err != nil {
		t.Fatal(err)
	}

	if response.Token != createToken || response.URL != "https://webpay3g.transbank.cl/webpayserver/bp_inscription.cgi" || response.TokenName != transbank.OneclickTokenName {
		t.Fatalf("response = %+v", response)
	}
	fake.AssertSent(func(r *httpclienttest.Request) bool {
		return sent("POST", oneclickBase+"inscriptions", map[string]any{
			"username": "test-username", "email": "test@email.com", "response_url": "http://app.com/return",
		})(r) && r.HasHeader("Tbk-Api-Key-Id", transbank.OneclickIntegrationKey)
	})
	events.AssertDispatched[transbank.RegistrationStarting]()
	events.AssertDispatched(func(e transbank.RegistrationStarted) bool { return e.Response == *response })
	logs.attrs(t, "Creating registration.")
	logs.attrs(t, "Response received.")
}

func TestOneclickConfirm(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.JSON(map[string]any{
		"response_code": 0, "tbk_user": tbkUser, "authorization_code": "123456", "card_type": "Visa", "card_number": "XXXXXXXXXXXX6623",
	}))
	events := eventtest.New(client)
	logs := captureLogs(t)

	transaction, err := transbank.OneclickConfirm(client.Context(), createToken)
	if err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(sent("PUT", oneclickBase+"inscriptions/"+createToken, nil))
	if transaction.TBKUser != tbkUser || transaction.CardType != "Visa" || transaction.Service != transbank.ServiceOneclick || transaction.Action != "confirm" {
		t.Fatalf("transaction = %+v", transaction)
	}
	events.AssertDispatched[transbank.RegistrationFinishing]()
	events.AssertDispatched(func(e transbank.RegistrationFinished) bool { return e.Transaction.TBKUser == tbkUser })
	masked := createToken[:8] + "..."
	if logs.attrs(t, "Finishing registration.")["tbk_user"] != masked || logs.attrs(t, "Response received.")["token"] != masked {
		t.Fatal("the registration token is not masked in the log")
	}
}

func TestOneclickDelete(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.Status(204))
	events := eventtest.New(client)
	logs := captureLogs(t)

	if err := transbank.OneclickDelete(client.Context(), tbkUser, "juanperez"); err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(sent("DELETE", oneclickBase+"inscriptions", map[string]any{"tbk_user": tbkUser, "username": "juanperez"}))
	events.AssertDispatched[transbank.RegistrationDeleting]()
	events.AssertDispatched(func(e transbank.RegistrationDeleted) bool { return e.Request.Attributes["tbk_user"] == tbkUser })
	if logs.attrs(t, "Deleting registration.")["api_request"].(map[string]any)["tbk_user"] != tbkUser[:8]+"..." {
		t.Fatal("tbk_user is not masked in the request log")
	}
	if len(logs.attrs(t, "Response received.")["raw_response"].(map[string]any)) != 0 {
		t.Fatal("raw_response is not empty")
	}
}

func TestOneclickDeleteAcceptsAnEmptyBody(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, httpclienttest.Status(200))

	if err := transbank.OneclickDelete(client.Context(), tbkUser, "juanperez"); err != nil {
		t.Fatalf("an empty 2xx body must be accepted: %v", err)
	}
}

func TestOneclickCommit(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.JSON(commitDetailBody))
	events := eventtest.New(client)
	logs := captureLogs(t)
	details := []transbank.Detail{{CommerceCode: transbank.OneclickIntegrationChildKey, BuyOrder: "child-test_buy_order", Amount: 1000, Installments: 1}}

	transaction, err := transbank.OneclickCommit(client.Context(), tbkUser, "juanperez", "test_buy_order", details)
	if err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(sent("POST", oneclickBase+"transactions", map[string]any{
		"tbk_user": tbkUser, "username": "juanperez", "buy_order": "test_buy_order",
		"details": []any{map[string]any{
			"commerce_code": transbank.OneclickIntegrationChildKey, "buy_order": "child-test_buy_order", "amount": 1000, "installments_number": 1,
		}},
	}))
	if !transaction.IsAllSuccessful() || len(transaction.Details) != 1 || transaction.Details[0].Action != "commit" ||
		transaction.Details[0].Service != transbank.ServiceOneclick || transaction.Details[0].AuthorizationCode != "1213" {
		t.Fatalf("transaction = %+v", transaction)
	}
	if card, ok := transaction.CreditCardNumber(); !ok || card != 6623 {
		t.Fatalf("card = %d, %v", card, ok)
	}
	events.AssertDispatched(func(e transbank.TransactionDetailedCharging) bool {
		return e.Request.Attributes["tbk_user"] == tbkUser // listeners get the raw request
	})
	events.AssertDispatched[transbank.TransactionDetailedCharged]()
	logs.attrs(t, "Committing transaction.")
}

func TestTbkUserIsMaskedInLogs(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, httpclienttest.JSON(map[string]any{"tbk_user": tbkUser, "response_code": 0}))
	logs := captureLogs(t)

	if _, err := transbank.OneclickConfirm(client.Context(), createToken); err != nil {
		t.Fatal(err)
	}

	received := logs.attrs(t, "Response received.")
	raw := received["raw_response"].(map[string]any)
	if raw["tbk_user"] != tbkUser[:8]+"..." {
		t.Fatalf("raw_response tbk_user = %v", raw["tbk_user"])
	}
	for _, record := range []map[string]any{received, logs.attrs(t, "Finishing registration.")} {
		if strings.Contains(sprint(record), tbkUser) {
			t.Fatalf("the raw tbk_user was logged: %v", record)
		}
	}
}

func TestOneclickCommitNeverLogsTheRawTbkUser(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, httpclienttest.JSON(commitDetailBody))
	logs := captureLogs(t)

	if _, err := transbank.OneclickCommit(client.Context(), tbkUser, "juanperez", "test_buy_order", nil); err != nil {
		t.Fatal(err)
	}

	masked := tbkUser[:8] + "..."
	request := logs.attrs(t, "Committing transaction.")
	if request["tbk_user"] != masked || request["api_request"].(map[string]any)["tbk_user"] != masked {
		t.Fatalf("request log = %v", request)
	}
	if logs.attrs(t, "Response received.")["api_request"].(map[string]any)["tbk_user"] != masked {
		t.Fatal("the response log shows the raw tbk_user")
	}
	if strings.Contains(sprint(request), tbkUser) || strings.Contains(sprint(logs.attrs(t, "Response received.")), tbkUser) {
		t.Fatal("the raw tbk_user was logged")
	}
}

func TestOneclickStatus(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.JSON(commitDetailBody))
	events := eventtest.New(client)
	logs := captureLogs(t)

	transaction, err := transbank.OneclickStatus(client.Context(), "test_buy_order")
	if err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(sent("GET", oneclickBase+"transactions/test_buy_order", nil))
	if transaction.BuyOrder != "test_buy_order" || transaction.Action != "status" || transaction.Details[0].Action != "status" {
		t.Fatalf("transaction = %+v", transaction)
	}
	events.AssertDispatched(func(e transbank.TransactionDetailedRetrieving) bool { return e.BuyOrder == "test_buy_order" })
	events.AssertDispatched[transbank.TransactionDetailedRetrieved]()
	if logs.attrs(t, "Retrieving transaction status.")["buy_order"] != "test_buy_order" {
		t.Fatal("buy_order is not logged")
	}
	logs.attrs(t, "Response received.")
}

func TestOneclickRefund(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.JSON(map[string]any{"type": "REVERSED"}))
	events := eventtest.New(client)

	transaction, err := transbank.OneclickRefund(client.Context(), "test_buy_order", transbank.OneclickIntegrationChildKey, "child-test_buy_order", 1000)
	if err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(sent("POST", oneclickBase+"transactions/test_buy_order/refunds", map[string]any{
		"buy_order": "test_buy_order", "commerce_code": transbank.OneclickIntegrationChildKey, "detail_buy_order": "child-test_buy_order", "amount": 1000,
	}))
	if transaction.Type != "REVERSED" {
		t.Fatalf("transaction = %+v", transaction)
	}
	events.AssertDispatched[transbank.TransactionDetailedRefunding]()
	events.AssertDispatched[transbank.TransactionDetailedRefunded]()
}

func TestOneclickCapture(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.JSON(map[string]any{
		"authorization_code": "1234", "authorization_date": "2020-04-03T01:49:50.181Z", "captured_amount": 50, "response_code": 0,
	}))
	events := eventtest.New(client)

	transaction, err := transbank.OneclickCapture(client.Context(), "test_buy_order", transbank.OneclickIntegrationChildKey, "1234", 1000)
	if err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(sent("PUT", oneclickBase+"transactions/capture", map[string]any{
		"commerce_code": transbank.OneclickIntegrationChildKey, "buy_order": "test_buy_order", "capture_amount": 1000, "authorization_code": "1234",
	}))
	if transaction.CapturedAmount != 50 || transaction.AuthorizationCode != "1234" {
		t.Fatalf("transaction = %+v", transaction)
	}
	events.AssertDispatched[transbank.TransactionDetailedCapturing]()
	events.AssertDispatched[transbank.TransactionDetailedCaptured]()
}
