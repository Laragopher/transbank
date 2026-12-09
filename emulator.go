package transbank

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/urls"
)

const (
	emulatorKeyPrefix = "transbank|emulator|"
	emulatorTTL       = 5 * time.Minute

	messageUnknownTransaction = "The transaction does not exist."
	messageAborted            = "Transaction has an invalid finished state: aborted"
	messageNotEmulated        = "This endpoint is not emulated."
)

// emulatorEntry is what the emulator remembers about one transaction: the
// data Webpay was created with, the options the emulator page chose, and the
// committed body once the commit succeeded.
type emulatorEntry struct {
	Amount       int64           `json:"amount"`
	BuyOrder     string          `json:"buy_order"`
	SessionID    string          `json:"session_id"`
	ReturnURL    string          `json:"return_url"`
	Result       string          `json:"result"`
	ReturnMethod string          `json:"return_method"`
	TokenKey     string          `json:"token_key"`
	TBK          string          `json:"tbk"`
	Committed    json.RawMessage `json:"committed,omitempty"`
}

// loadEntry reads the emulator entry of the token from the default cache. The
// boolean is false when the token is unknown or expired.
func loadEntry(ctx context.Context, token string) (emulatorEntry, bool, error) {
	return cache.Get[emulatorEntry](ctx, emulatorKeyPrefix+token)
}

// saveEntry stores the emulator entry of the token in the default cache for
// five minutes.
func saveEntry(ctx context.Context, token string, entry emulatorEntry) error {
	return cache.Put(ctx, emulatorKeyPrefix+token, entry, emulatorTTL)
}

// emulatorTransport is the fake Transbank. It answers the Webpay create,
// commit and status calls from the cache, and 501 for everything else.
type emulatorTransport struct {
	ctx context.Context
	cfg Config
}

// newEmulatorTransport returns the fake Transbank for both Transbank hosts.
// It is built per call because it needs the application of ctx to reach the
// cache and to build the emulator page URL.
func newEmulatorTransport(ctx context.Context, cfg Config) http.RoundTripper {
	return emulatorTransport{ctx: ctx, cfg: cfg}
}

// RoundTrip answers the request like Transbank does and wraps the answer in
// a JSON response. It returns an error only when the cache fails.
func (t emulatorTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	status, body, err := t.answer(req)
	if err != nil {
		return nil, err
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	return &http.Response{
		Status:        strconv.Itoa(status) + " " + http.StatusText(status),
		StatusCode:    status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        http.Header{"Content-Type": {"application/json"}},
		Body:          io.NopCloser(bytes.NewReader(payload)),
		ContentLength: int64(len(payload)),
		Request:       req,
	}, nil
}

// answer dispatches on the method and the path like Transbank does: POST
// transactions creates, PUT and GET transactions/{token} commit and read
// status. Refunds, captures and Oneclick are not emulated and answer 501.
func (t emulatorTransport) answer(req *http.Request) (int, any, error) {
	// Only the Webpay base path is emulated.
	resource, webpay := strings.CutPrefix(req.URL.EscapedPath(), "/"+webpayPath)
	if !webpay {
		return http.StatusNotImplemented, errorBody(messageNotEmulated), nil
	}

	if req.Method == http.MethodPost && resource == "transactions" {
		return t.create(req)
	}
	if token, ok := transactionToken(resource); ok && (req.Method == http.MethodPut || req.Method == http.MethodGet) {
		return t.transaction(token, req.Method == http.MethodPut)
	}

	return http.StatusNotImplemented, errorBody(messageNotEmulated), nil
}

// transactionToken returns the token of a resource shaped transactions/{token},
// with exactly one segment after "transactions/". The boolean is false for any
// other resource, such as transactions/{token}/refunds.
func transactionToken(resource string) (string, bool) {
	escaped, found := strings.CutPrefix(resource, "transactions/")
	if !found || strings.Contains(escaped, "/") {
		return "", false
	}

	token, _ := url.PathUnescape(escaped)

	return token, true
}

// errorBody builds the JSON error body of Transbank.
func errorBody(message string) map[string]string {
	return map[string]string{"error_message": message}
}

// create stores a new transaction from the request JSON and answers with its
// token and the URL of the emulator page.
func (t emulatorTransport) create(req *http.Request) (int, any, error) {
	var entry emulatorEntry
	if req.Body != nil {
		// A body that is not JSON leaves the entry empty, like a missing key in PHP.
		_ = json.NewDecoder(req.Body).Decode(&entry)
	}
	entry.Result, entry.ReturnMethod, entry.TokenKey, entry.TBK, entry.Committed = "", "", "", "", nil

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return 0, nil, err
	}
	token := hex.EncodeToString(raw)
	if err := saveEntry(t.ctx, token, entry); err != nil {
		return 0, nil, err
	}

	return http.StatusOK, map[string]string{
		"token": token,
		"url":   urls.To(t.ctx, "/"+strings.Trim(t.cfg.Emulator.Path, "/")),
	}, nil
}

// transaction answers a commit (commit true) or a status read of the token.
// A commit of the result approve or reject answers 200 and stores the body;
// any other result, or none chosen yet, answers 422.
func (t emulatorTransport) transaction(token string, commit bool) (int, any, error) {
	entry, found, err := loadEntry(t.ctx, token)
	if err != nil {
		return 0, nil, err
	}
	if !found {
		return http.StatusNotFound, errorBody(messageUnknownTransaction), nil
	}

	if !commit {
		return entry.status()
	}

	return t.commit(token, entry)
}

// status answers the read of a transaction: the committed body when there is
// one, and INITIALIZED before the commit.
func (e emulatorEntry) status() (int, any, error) {
	if len(e.Committed) > 0 {
		return http.StatusOK, e.Committed, nil
	}

	body := e.baseBody()
	body["status"] = "INITIALIZED"

	return http.StatusOK, body, nil
}

// commit answers the commit of a transaction from the result the emulator page
// chose, and stores the committed body so later reads return it. A result
// other than approve or reject answers 422.
func (t emulatorTransport) commit(token string, entry emulatorEntry) (int, any, error) {
	body := entry.baseBody()
	body["vci"] = "TSY"
	body["payment_type_code"] = "VD"
	switch entry.Result {
	case "approve":
		code, err := rand.Int(rand.Reader, big.NewInt(9000))
		if err != nil {
			return 0, nil, err
		}
		body["status"] = StatusAuthorized
		body["authorization_code"] = strconv.FormatInt(code.Int64()+1000, 10)
		body["response_code"] = 0
	case "reject":
		body["status"] = StatusFailed
		body["authorization_code"] = "000000"
		body["response_code"] = -1
	default:
		return http.StatusUnprocessableEntity, errorBody(messageAborted), nil
	}

	committed, err := json.Marshal(body)
	if err != nil {
		return 0, nil, err
	}
	entry.Committed = committed
	if err := saveEntry(t.ctx, token, entry); err != nil {
		return 0, nil, err
	}

	return http.StatusOK, body, nil
}

// baseBody returns the fields every emulated transaction body shares.
func (e emulatorEntry) baseBody() map[string]any {
	now := time.Now()

	return map[string]any{
		"amount":              e.Amount,
		"buy_order":           e.BuyOrder,
		"session_id":          e.SessionID,
		"card_detail":         map[string]string{"card_number": "0000"},
		"accounting_date":     now.Format("0102"),
		"transaction_date":    now.Format("2006-01-02T15:04:05.000Z07:00"),
		"installments_number": 0,
	}
}
