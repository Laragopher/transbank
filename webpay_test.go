package transbank_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/eventtest"
	"go.laravel.com/httpclienttest"

	"github.com/laragopher/transbank"
)

const (
	webpayBase  = "https://webpay3gint.transbank.cl/rswebpaytransaction/api/webpay/v1.3/transactions"
	commitToken = "01abd1b55849b31783b352ebcb6adaf1f7d0dab7476aac499568c01585c5e289"
	createToken = "01ab1cc073c91fe5fc08a1b3b00ac3f63033a0e3dbdfdb1fde55c044ed8161b6"
)

var commitBody = map[string]any{
	"vci": "TSY", "amount": 10000, "status": "AUTHORIZED", "buy_order": "test_buy_order",
	"session_id": "test_session", "card_detail": map[string]any{"card_number": 6623},
	"accounting_date": "0324", "transaction_date": "2021-01-24T22:16:48.562Z",
	"authorization_code": "1213", "payment_type_code": "VN", "response_code": 0, "installments_number": 0,
}

func TestWebpayCreate(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.JSON(map[string]any{"token": createToken, "url": "https://webpay3g.transbank.cl/webpayserver/initTransaction"}))
	events := eventtest.New(client)
	logs := captureLogs(t)

	response, err := transbank.WebpayCreate(client.Context(), "test-buyOrder", 100, "http://app.com/return")
	if err != nil {
		t.Fatal(err)
	}

	if response.Token != createToken || response.URL != "https://webpay3g.transbank.cl/webpayserver/initTransaction" || response.TokenName != transbank.WebpayTokenName {
		t.Fatalf("response = %+v", response)
	}
	fake.AssertSent(sent("POST", webpayBase, map[string]any{
		"buy_order": "test-buyOrder", "amount": 100, "session_id": "no-session-id", "return_url": "http://app.com/return",
	}))
	events.AssertDispatched[transbank.TransactionCreating]()
	events.AssertDispatched(func(e transbank.TransactionCreated) bool {
		return e.Response == *response && e.Request.Action == "create"
	})
	logs.attrs(t, "Creating transaction.")
	if logs.attrs(t, "Response received.")["raw_response"].(map[string]any)["token"] != createToken {
		t.Fatal("raw_response misses the token")
	}
}

func TestWebpayCommit(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.JSON(commitBody))
	events := eventtest.New(client)
	logs := captureLogs(t)

	transaction, err := transbank.WebpayCommit(client.Context(), commitToken)
	if err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(sent("PUT", webpayBase+"/"+commitToken, nil))
	if !transaction.IsSuccessful() || transaction.Amount != 10000 || transaction.BuyOrder != "test_buy_order" ||
		transaction.Service != transbank.ServiceWebpay || transaction.Action != "commit" {
		t.Fatalf("transaction = %+v", transaction)
	}
	if card, ok := transaction.CreditCardNumber(); !ok || card != 6623 {
		t.Fatalf("card = %d, %v", card, ok)
	}
	events.AssertDispatched(func(e transbank.TransactionCompleted) bool { return e.Transaction.AuthorizationCode == "1213" })
	if logs.attrs(t, "Committing transaction.")["token"] != commitToken || logs.attrs(t, "Response received.")["token"] != commitToken {
		t.Fatal("the token is not logged")
	}
}

func TestWebpayStatus(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.JSON(map[string]any{"status": "INITIALIZED", "buy_order": "test_buy_order", "amount": 10000}))
	events := eventtest.New(client)
	logs := captureLogs(t)

	transaction, err := transbank.WebpayStatus(client.Context(), commitToken)
	if err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(sent("GET", webpayBase+"/"+commitToken, nil))
	if transaction.Status != "INITIALIZED" || transaction.IsSuccessful() || transaction.Action != "status" {
		t.Fatalf("transaction = %+v", transaction)
	}
	events.AssertNothingDispatched()
	logs.attrs(t, "Retrieving transaction status.")
	logs.attrs(t, "Response received.")
}

func TestWebpayRefund(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.JSON(map[string]any{
		"type": "NULLIFIED", "authorization_code": "123456", "authorization_date": "2019-03-20T20:18:20Z",
		"nullified_amount": 1000, "balance": 0, "response_code": 0,
	}))
	events := eventtest.New(client)
	logs := captureLogs(t)

	transaction, err := transbank.WebpayRefund(client.Context(), commitToken, 1000)
	if err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(sent("POST", webpayBase+"/"+commitToken+"/refunds", map[string]any{"amount": 1000}))
	if !transaction.IsSuccessful() || transaction.NullifiedAmount != 1000 {
		t.Fatalf("transaction = %+v", transaction)
	}
	events.AssertDispatched[transbank.TransactionCompleted]()
	logs.attrs(t, "Refunding transaction.")
}

func TestWebpayRefundDoesNotFireCreating(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, httpclienttest.JSON(map[string]any{"type": "REVERSED"}))
	events := eventtest.New(client)

	if _, err := transbank.WebpayRefund(client.Context(), commitToken, 1000); err != nil {
		t.Fatal(err)
	}

	events.AssertNotDispatched[transbank.TransactionCreating]()
	events.AssertDispatched[transbank.TransactionCompleted]()
}

func TestWebpayRefundResults(t *testing.T) {
	tests := map[string]struct {
		body       map[string]any
		status     int
		successful bool
	}{
		"error response":      {map[string]any{"error_message": "Amount to refund is bigger than authorized"}, 422, false},
		"already nullified":   {map[string]any{"error_message": "Transaction already NULLIFIED"}, 422, false},
		"reversed type":       {map[string]any{"type": "REVERSED"}, 200, true},
		"nullified with code": {map[string]any{"type": "NULLIFIED", "balance": 0, "authorization_code": "121696", "response_code": 0, "authorization_date": "2026-11-17T05:37:56.319Z", "nullified_amount": 115203}, 200, true},
		"already reversed":    {map[string]any{"error_message": "Transaction already REVERSED"}, 422, false},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			client := newApp(t)
			fakeTransbank(client, httpclienttest.JSON(test.body).WithStatus(test.status))

			transaction, err := transbank.WebpayRefund(client.Context(), commitToken, 1000)
			if err != nil {
				t.Fatal(err)
			}

			if transaction.IsSuccessful() != test.successful || transaction.HasFailed() == test.successful {
				t.Fatalf("successful = %v, want %v", transaction.IsSuccessful(), test.successful)
			}
			if _, failed := test.body["error_message"]; failed && transaction.ErrorMessage != test.body["error_message"] {
				t.Fatalf("error message = %q", transaction.ErrorMessage)
			}
		})
	}
}

func TestWebpayCapture(t *testing.T) {
	const token = "e074d38c628122c63e5c0986368ece22974d6fee1440617d85873b7b4efa48a3"
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.JSON(map[string]any{
		"token": token, "authorization_code": "123456", "authorization_date": "2019-03-20T20:18:20Z", "captured_amount": 1000, "response_code": 0,
	}))
	events := eventtest.New(client)
	logs := captureLogs(t)

	transaction, err := transbank.WebpayCapture(client.Context(), token, "test_buy_order", "123456", 1000)
	if err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(sent("PUT", webpayBase+"/"+token+"/capture", map[string]any{
		"buy_order": "test_buy_order", "authorization_code": "123456", "capture_amount": 1000,
	}))
	if transaction.CapturedAmount != 1000 || transaction.Action != "capture" {
		t.Fatalf("transaction = %+v", transaction)
	}
	events.AssertDispatched(func(e transbank.TransactionCompleted) bool { return e.Request.Action == "capture" })
	logs.attrs(t, "Capturing transaction.")
}

func TestPathParametersAreEscaped(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.JSON(commitBody))

	if _, err := transbank.WebpayStatus(client.Context(), "a/b c"); err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(r *httpclienttest.Request) bool {
		return r.Method == http.MethodGet && strings.HasSuffix(r.URL, "/transactions/a%2Fb%20c")
	})
}

func TestWebpayServerErrorIsAnError(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, httpclienttest.JSON(map[string]any{"error_message": "boom"}).WithStatus(400))

	if _, err := transbank.WebpayCommit(client.Context(), commitToken); !errors.Is(err, transbank.ErrClient) {
		t.Fatalf("err = %v", err)
	}
}

// recorder is a slog handler that keeps every record, to assert the debug log.
type recorder struct {
	mu      sync.Mutex
	records []slog.Record
}

func (*recorder) Enabled(context.Context, slog.Level) bool { return true }
func (r *recorder) WithAttrs([]slog.Attr) slog.Handler     { return r }
func (r *recorder) WithGroup(string) slog.Handler          { return r }

func (r *recorder) Handle(_ context.Context, record slog.Record) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.records = append(r.records, record)

	return nil
}

// captureLogs makes the recorder the default logger until the test ends. The
// caller must not run in parallel.
func captureLogs(t *testing.T) *recorder {
	t.Helper()
	previous, rec := slog.Default(), &recorder{}
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return rec
}

// attrs returns the attributes of the only record with the message, failing
// the test when there is not exactly one.
func (r *recorder) attrs(t *testing.T, message string) map[string]any {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()

	var found map[string]any
	count := 0
	for _, record := range r.records {
		if record.Message != message {
			continue
		}
		count++
		found = map[string]any{}
		record.Attrs(func(attr slog.Attr) bool {
			found[attr.Key] = attr.Value.Any()

			return true
		})
	}
	if count != 1 {
		t.Fatalf("%d log records with message %q, want 1", count, message)
	}

	return found
}

// sent matches a request by verb, URL and JSON body. A nil body matches any
// body, so reads and empty commits are matched by verb and URL alone.
func sent(method, url string, body map[string]any) func(*httpclienttest.Request) bool {
	return func(r *httpclienttest.Request) bool {
		if r.Method != method || r.URL != url {
			return false
		}
		if body == nil {
			return len(r.Data()) == 0
		}
		want, _ := json.Marshal(body)
		got, _ := json.Marshal(r.Data())

		return string(want) == string(got)
	}
}

// sprint renders a log record for a "never contains" check.
func sprint(value map[string]any) string { return fmt.Sprint(value) }
