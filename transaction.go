package transbank

import (
	"encoding/json"
	"strconv"
)

// The status values Transbank reports for a transaction.
const (
	// StatusAuthorized marks an authorized transaction.
	StatusAuthorized = "AUTHORIZED"
	// StatusNullified marks a fully nullified transaction.
	StatusNullified = "NULLIFIED"
	// StatusReversed marks a reversed transaction.
	StatusReversed = "REVERSED"
	// StatusPartiallyNullified marks a partially nullified transaction.
	StatusPartiallyNullified = "PARTIALLY_NULLIFIED"
	// StatusCaptured marks a captured transaction.
	StatusCaptured = "CAPTURED"
	// StatusFailed marks a failed transaction.
	StatusFailed = "FAILED"
)

// CardNumber is a card number as Transbank sends it, masked or not. It
// decodes from a JSON string or a JSON number.
type CardNumber string

// UnmarshalJSON decodes a JSON string, a JSON number or null.
func (c *CardNumber) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}

	if data[0] != '"' {
		var number json.Number
		if err := json.Unmarshal(data, &number); err != nil {
			return err
		}

		*c = CardNumber(number)

		return nil
	}

	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return err
	}

	*c = CardNumber(text)

	return nil
}

// lastFour returns the last four characters of the number read as an integer,
// like PHP's (int) substr(number, -4). Text that is not a number gives 0.
func (c CardNumber) lastFour() int {
	text := string(c)
	if len(text) > 4 {
		text = text[len(text)-4:]
	}

	digits, _ := strconv.Atoi(text)

	return digits
}

// CardDetail holds the card data of a transaction.
type CardDetail struct {
	// CardNumber is the masked or partial card number.
	CardNumber CardNumber `json:"card_number"`
}

// Transaction is a Transbank transaction, or the answer to an action on one.
type Transaction struct {
	// Service is the Transbank product that produced the transaction.
	Service Service `json:"-"`
	// Action is the action that produced the transaction, like "commit".
	Action             string      `json:"-"`
	Vci                string      `json:"vci,omitempty"`
	Amount             int64       `json:"amount,omitempty"`
	Status             string      `json:"status,omitempty"`
	BuyOrder           string      `json:"buy_order,omitempty"`
	SessionID          string      `json:"session_id,omitempty"`
	CardDetail         *CardDetail `json:"card_detail,omitempty"`
	CardNumber         CardNumber  `json:"card_number,omitempty"`
	AccountingDate     string      `json:"accounting_date,omitempty"`
	TransactionDate    string      `json:"transaction_date,omitempty"`
	AuthorizationCode  string      `json:"authorization_code,omitempty"`
	AuthorizationDate  string      `json:"authorization_date,omitempty"`
	PaymentTypeCode    string      `json:"payment_type_code,omitempty"`
	ResponseCode       *int        `json:"response_code,omitempty"`
	InstallmentsNumber int64       `json:"installments_number,omitempty"`
	InstallmentsAmount int64       `json:"installments_amount,omitempty"`
	Balance            int64       `json:"balance,omitempty"`
	NullifiedAmount    int64       `json:"nullified_amount,omitempty"`
	CapturedAmount     int64       `json:"captured_amount,omitempty"`
	Type               string      `json:"type,omitempty"`
	Token              string      `json:"token,omitempty"`
	TBKUser            string      `json:"tbk_user,omitempty"`
	CardType           string      `json:"card_type,omitempty"`
	ErrorMessage       string      `json:"error_message,omitempty"`
	TBKIDSesion        string      `json:"TBK_ID_SESION,omitempty"`
	TBKIDSession       string      `json:"TBK_ID_SESSION,omitempty"`
	TBKOrdenCompra     string      `json:"TBK_ORDEN_COMPRA,omitempty"`

	// statusPresent is true when the decoded JSON object had a "status" key.
	statusPresent bool
}

// UnmarshalJSON decodes the transaction and records whether the JSON object
// had a "status" key, because an empty status is not the same as no status.
func (t *Transaction) UnmarshalJSON(data []byte) error {
	// The alias has no methods, so decoding it does not call this method again.
	type alias Transaction

	var plain alias
	if err := json.Unmarshal(data, &plain); err != nil {
		return err
	}

	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return err
	}

	_, plain.statusPresent = keys["status"]
	*t = Transaction(plain)

	return nil
}

// IsSuccessful reports whether the transaction was approved.
//
// A transaction with a TBK session and a TBK buy order is the answer of an
// aborted payment and is never successful. With a response code, it is
// successful when the code is 0 and, if a status is present, the status is a
// successful one. Without a response code, only a refund without an error
// message and of type REVERSED or NULLIFIED is successful.
func (t Transaction) IsSuccessful() bool {
	if t.isAbortedReturn() {
		return false
	}
	if t.ResponseCode == nil {
		return t.isSuccessfulRefund()
	}

	return *t.ResponseCode == 0 && t.hasSuccessfulStatus()
}

// isAbortedReturn reports whether the transaction is the answer of an aborted
// payment: it carries a TBK session and a TBK buy order.
func (t Transaction) isAbortedReturn() bool {
	return (t.TBKIDSesion != "" || t.TBKIDSession != "") && t.TBKOrdenCompra != ""
}

// isSuccessfulRefund reports whether a transaction without a response code is
// a refund that Transbank accepted: no error message and type REVERSED or
// NULLIFIED.
func (t Transaction) isSuccessfulRefund() bool {
	return t.Action == "refund" && t.ErrorMessage == "" &&
		(t.Type == StatusReversed || t.Type == StatusNullified)
}

// hasSuccessfulStatus reports whether the status allows success. A missing
// status does, but a present empty one does not.
func (t Transaction) hasSuccessfulStatus() bool {
	if !t.statusPresent {
		return true
	}

	switch t.Status {
	case StatusAuthorized, StatusNullified, StatusReversed, StatusPartiallyNullified, StatusCaptured:
		return true
	}

	return false
}

// IsNotSuccessful reports whether the transaction was not approved.
func (t Transaction) IsNotSuccessful() bool {
	return !t.IsSuccessful()
}

// HasFailed is an alias of [Transaction.IsNotSuccessful].
func (t Transaction) HasFailed() bool {
	return t.IsNotSuccessful()
}

// CreditCardNumber returns the last four digits of the card number, read from
// CardNumber first and from CardDetail second. The boolean is false when the
// transaction has no card number.
func (t Transaction) CreditCardNumber() (int, bool) {
	if t.CardNumber != "" {
		return t.CardNumber.lastFour(), true
	}

	return t.CardDetail.creditCardNumber()
}

// creditCardNumber returns the last four digits of a possibly nil card detail.
func (c *CardDetail) creditCardNumber() (int, bool) {
	if c == nil || c.CardNumber == "" {
		return 0, false
	}

	return c.CardNumber.lastFour(), true
}

// TransactionDetailed is a Oneclick transaction with one detail per child
// commerce.
type TransactionDetailed struct {
	// Service is the Transbank product that produced the transaction.
	Service Service `json:"-"`
	// Action is the action that produced the transaction, like "commit".
	Action            string        `json:"-"`
	BuyOrder          string        `json:"buy_order,omitempty"`
	SessionID         string        `json:"session_id,omitempty"`
	CardDetail        *CardDetail   `json:"card_detail,omitempty"`
	AccountingDate    string        `json:"accounting_date,omitempty"`
	TransactionDate   string        `json:"transaction_date,omitempty"`
	Type              string        `json:"type,omitempty"`
	AuthorizationCode string        `json:"authorization_code,omitempty"`
	AuthorizationDate string        `json:"authorization_date,omitempty"`
	NullifiedAmount   int64         `json:"nullified_amount,omitempty"`
	Balance           int64         `json:"balance,omitempty"`
	CapturedAmount    int64         `json:"captured_amount,omitempty"`
	ResponseCode      *int          `json:"response_code,omitempty"`
	ErrorMessage      string        `json:"error_message,omitempty"`
	Details           []Transaction `json:"details,omitempty"`
}

// UnmarshalJSON decodes the transaction and copies its card detail into each
// detail that has none.
func (t *TransactionDetailed) UnmarshalJSON(data []byte) error {
	// The alias has no methods, so decoding it does not call this method again.
	type alias TransactionDetailed

	var plain alias
	if err := json.Unmarshal(data, &plain); err != nil {
		return err
	}

	for i := range plain.Details {
		if plain.Details[i].CardDetail == nil {
			plain.Details[i].CardDetail = plain.CardDetail
		}
	}

	*t = TransactionDetailed(plain)

	return nil
}

// IsAllSuccessful reports whether every detail has a response code of 0. A
// detail without a response code is not successful.
func (t TransactionDetailed) IsAllSuccessful() bool {
	for _, detail := range t.Details {
		if detail.ResponseCode == nil || *detail.ResponseCode != 0 {
			return false
		}
	}

	return true
}

// IsNotAllSuccessful reports whether some detail was not successful.
func (t TransactionDetailed) IsNotAllSuccessful() bool {
	return !t.IsAllSuccessful()
}

// CreditCardNumber returns the last four digits of the card number. The
// boolean is false when the transaction has no card number.
func (t TransactionDetailed) CreditCardNumber() (int, bool) {
	return t.CardDetail.creditCardNumber()
}
