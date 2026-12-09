package transbank_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/laragopher/transbank"
)

func decodeTransaction(t *testing.T, body string, action string) transbank.Transaction {
	t.Helper()

	var transaction transbank.Transaction
	if err := json.Unmarshal([]byte(body), &transaction); err != nil {
		t.Fatal(err)
	}
	transaction.Action = action

	return transaction
}

func TestTransactionWithZeroCodeAndEmptyStatusFails(t *testing.T) {
	transaction := decodeTransaction(t, `{"response_code":0,"status":""}`, "")

	if transaction.IsSuccessful() || !transaction.IsNotSuccessful() || !transaction.HasFailed() {
		t.Fatal("an empty status must fail")
	}
}

func TestTransactionIsSuccessfulMatrix(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{"code zero", `{"response_code":0}`, true},
		{"code zero authorized", `{"response_code":0,"status":"AUTHORIZED"}`, true},
		{"code zero failed status", `{"response_code":0,"status":"FAILED"}`, false},
		{"code one", `{"response_code":1}`, false},
		{"empty", `{}`, false},
		{"tbk session", `{"TBK_ID_SESSION":"a","TBK_ORDEN_COMPRA":"b","response_code":0}`, false},
		{"tbk sesion", `{"TBK_ID_SESION":"a","TBK_ORDEN_COMPRA":"b","response_code":0}`, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := decodeTransaction(t, test.body, "commit").IsSuccessful(); got != test.want {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}

func TestTransactionRefundRules(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		action string
		want   bool
	}{
		{"reversed", `{"type":"REVERSED"}`, "refund", true},
		{"nullified with code", `{"type":"NULLIFIED","response_code":0}`, "refund", true},
		{"nullified without code", `{"type":"NULLIFIED","authorization_code":"123456","balance":0}`, "refund", true},
		{"error message", `{"type":"NULLIFIED","error_message":"Amount to refund is bigger than authorized"}`, "refund", false},
		{"already reversed", `{"type":"REVERSED","error_message":"Transaction already REVERSED"}`, "refund", false},
		{"commit reversed", `{"type":"REVERSED"}`, "commit", false},
		{"status nullified", `{"type":"NULLIFIED"}`, "status", false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := decodeTransaction(t, test.body, test.action).IsSuccessful(); got != test.want {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}

func TestTransactionCreditCardNumber(t *testing.T) {
	for _, input := range []string{`"XXXXXXXXXXXX6623"`, `"6623"`, `6623`} {
		nested := decodeTransaction(t, `{"card_detail":{"card_number":`+input+`}}`, "")
		if got, ok := nested.CreditCardNumber(); !ok || got != 6623 {
			t.Fatalf("nested %s: got %d, %v", input, got, ok)
		}

		top := decodeTransaction(t, `{"card_number":`+input+`}`, "")
		if got, ok := top.CreditCardNumber(); !ok || got != 6623 {
			t.Fatalf("top-level %s: got %d, %v", input, got, ok)
		}
	}
}

func TestTransactionCreditCardNumberIsAbsent(t *testing.T) {
	if _, ok := decodeTransaction(t, `{}`, "").CreditCardNumber(); ok {
		t.Fatal("expected no card number")
	}
}

func TestTransactionJSONRoundTrip(t *testing.T) {
	body := `{"vci":"TSY","amount":10000,"status":"AUTHORIZED","buy_order":"o","card_detail":{"card_number":"6623"},` +
		`"authorization_code":"000000","response_code":0,"installments_number":2}`
	transaction := decodeTransaction(t, body, "")

	encoded, err := json.Marshal(transaction)
	if err != nil {
		t.Fatal(err)
	}

	var got, want map[string]any
	_ = json.Unmarshal(encoded, &got)
	_ = json.Unmarshal([]byte(body), &want)

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %s", encoded)
	}
	if transaction.AuthorizationCode != "000000" {
		t.Fatal("leading zeros were lost")
	}
}

func TestTransactionDetailedIsAllSuccessful(t *testing.T) {
	var detailed transbank.TransactionDetailed
	_ = json.Unmarshal([]byte(`{"details":[{"response_code":0},{"response_code":0}]}`), &detailed)

	if !detailed.IsAllSuccessful() || detailed.IsNotAllSuccessful() {
		t.Fatal("expected all successful")
	}
}

func TestTransactionDetailedIsNotAllSuccessful(t *testing.T) {
	var detailed transbank.TransactionDetailed
	_ = json.Unmarshal([]byte(`{"details":[{"response_code":0},{"response_code":1}]}`), &detailed)

	if detailed.IsAllSuccessful() || !detailed.IsNotAllSuccessful() {
		t.Fatal("expected not all successful")
	}
}

func TestIsAllSuccessfulFailsWhenAResponseCodeIsMissing(t *testing.T) {
	var detailed transbank.TransactionDetailed
	_ = json.Unmarshal([]byte(`{"details":[{"response_code":0},{"status":"AUTHORIZED"}]}`), &detailed)

	if detailed.IsAllSuccessful() {
		t.Fatal("a detail without response code must not be successful")
	}
}

func TestTransactionDetailedCreditCardNumber(t *testing.T) {
	var detailed transbank.TransactionDetailed
	_ = json.Unmarshal([]byte(`{"card_detail":{"card_number":"1234"}}`), &detailed)

	if got, ok := detailed.CreditCardNumber(); !ok || got != 1234 {
		t.Fatalf("got %d, %v", got, ok)
	}

	var invalid transbank.TransactionDetailed
	_ = json.Unmarshal([]byte(`{"invalid":{"card_number":"1234"}}`), &invalid)

	if _, ok := invalid.CreditCardNumber(); ok {
		t.Fatal("expected no card number")
	}
}

func TestTransactionDetailedDetailsInheritTheCard(t *testing.T) {
	var detailed transbank.TransactionDetailed
	_ = json.Unmarshal([]byte(`{"card_detail":{"card_number":"1234"},"details":[{"amount":1},{"amount":2,"card_detail":{"card_number":"9999"}}]}`), &detailed)

	if len(detailed.Details) != 2 {
		t.Fatalf("got %d details", len(detailed.Details))
	}
	if got, _ := detailed.Details[0].CreditCardNumber(); got != 1234 {
		t.Fatalf("first detail: got %d", got)
	}
	if got, _ := detailed.Details[1].CreditCardNumber(); got != 9999 {
		t.Fatalf("detail keys must win: got %d", got)
	}
}
