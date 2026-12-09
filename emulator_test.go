package transbank_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/crypt"

	"github.com/laragopher/transbank"
)

// emulatorApp boots an application with the emulator enabled and no fake HTTP
// client, so every SDK call reaches the emulator transport.
func emulatorApp(t *testing.T) context.Context {
	t.Helper()

	return newAppEnv(t, map[string]string{"TRANSBANK_EMULATOR": "true"}).Context()
}

// createEmulated creates the transaction the PHP tests create.
func createEmulated(t *testing.T, ctx context.Context) *transbank.Response {
	t.Helper()
	response, err := transbank.WebpayCreate(ctx, "order-1", 1000, "http://localhost/return")
	if err != nil {
		t.Fatal(err)
	}

	return response
}

// chooseResult stores the result the emulator page would store for the token.
func chooseResult(t *testing.T, ctx context.Context, token, result string) {
	t.Helper()
	key := "transbank|emulator|" + token
	entry, found, err := cache.Get[transbank.EmulatorEntry](ctx, key)
	if err != nil || !found {
		t.Fatalf("entry of %s: found %v, err %v", token, found, err)
	}
	entry.Result = result
	if err := transbank.SaveEmulatorEntry(ctx, token, entry); err != nil {
		t.Fatal(err)
	}
}

func TestEmulatorCreateReturnsTheLocalEmulatorURL(t *testing.T) {
	ctx := emulatorApp(t)
	response := createEmulated(t, ctx)

	if response.URL != "http://localhost/transbank/emulator" {
		t.Fatalf("URL = %q", response.URL)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(response.Token) {
		t.Fatalf("token = %q, want 64 hex characters", response.Token)
	}
	entry, found, err := cache.Get[transbank.EmulatorEntry](ctx, "transbank|emulator|"+response.Token)
	if err != nil || !found || entry.BuyOrder != "order-1" || entry.Amount != 1000 || entry.ReturnURL != "http://localhost/return" {
		t.Fatalf("entry = %+v, found %v, err %v", entry, found, err)
	}
}

func TestEmulatorCommitApprovesTheSelectedResult(t *testing.T) {
	ctx := emulatorApp(t)
	response := createEmulated(t, ctx)
	chooseResult(t, ctx, response.Token, "approve")

	transaction, err := transbank.WebpayCommit(ctx, response.Token)
	if err != nil {
		t.Fatal(err)
	}
	card, _ := transaction.CreditCardNumber()
	if transaction.Status != "AUTHORIZED" || transaction.ResponseCode == nil || *transaction.ResponseCode != 0 ||
		transaction.BuyOrder != "order-1" || transaction.Amount != 1000 || card != 0 || !transaction.IsSuccessful() {
		t.Fatalf("transaction = %+v", transaction)
	}
}

func TestEmulatorCommitRejectsTheSelectedResult(t *testing.T) {
	ctx := emulatorApp(t)
	response := createEmulated(t, ctx)
	chooseResult(t, ctx, response.Token, "reject")

	transaction, err := transbank.WebpayCommit(ctx, response.Token)
	if err != nil {
		t.Fatal(err)
	}
	if transaction.Status != "FAILED" || transaction.ResponseCode == nil || *transaction.ResponseCode != -1 ||
		transaction.AuthorizationCode != "000000" || transaction.IsSuccessful() {
		t.Fatalf("transaction = %+v", transaction)
	}
}

func TestEmulatorCommitOfAnAbortedOrFailedResultIsRefused(t *testing.T) {
	for _, result := range []string{"abort", "fail", ""} {
		t.Run("result "+result, func(t *testing.T) {
			ctx := emulatorApp(t)
			response := createEmulated(t, ctx)
			chooseResult(t, ctx, response.Token, result)

			transaction, err := transbank.WebpayCommit(ctx, response.Token)
			if err != nil {
				t.Fatal(err)
			}
			if transaction.ErrorMessage != "Transaction has an invalid finished state: aborted" || transaction.IsSuccessful() {
				t.Fatalf("transaction = %+v", transaction)
			}
		})
	}
}

func TestEmulatorCommitOfAnUnknownTokenFails(t *testing.T) {
	_, err := transbank.WebpayCommit(emulatorApp(t), "unknown")

	var tbk *transbank.Error
	if !errors.Is(err, transbank.ErrClient) || !errors.As(err, &tbk) || tbk.Message != "The transaction does not exist." {
		t.Fatalf("err = %v", err)
	}
}

func TestEmulatorStatusIsInitializedBeforeTheResultIsSelected(t *testing.T) {
	ctx := emulatorApp(t)
	response := createEmulated(t, ctx)

	transaction, err := transbank.WebpayStatus(ctx, response.Token)
	if err != nil {
		t.Fatal(err)
	}
	if transaction.Status != "INITIALIZED" || transaction.BuyOrder != "order-1" || transaction.Amount != 1000 {
		t.Fatalf("transaction = %+v", transaction)
	}
}

func TestEmulatorStatusAfterCommitReturnsTheCommittedResult(t *testing.T) {
	ctx := emulatorApp(t)
	response := createEmulated(t, ctx)
	chooseResult(t, ctx, response.Token, "approve")
	committed, err := transbank.WebpayCommit(ctx, response.Token)
	if err != nil {
		t.Fatal(err)
	}

	transaction, err := transbank.WebpayStatus(ctx, response.Token)
	if err != nil {
		t.Fatal(err)
	}
	if transaction.Status != "AUTHORIZED" || transaction.AuthorizationCode != committed.AuthorizationCode {
		t.Fatalf("transaction = %+v, committed %+v", transaction, committed)
	}
}

func TestEmulatorDoesNotEmulateRefundsCapturesOrOneclick(t *testing.T) {
	ctx := emulatorApp(t)
	response := createEmulated(t, ctx)
	calls := map[string]error{}
	_, calls["refund"] = transbank.WebpayRefund(ctx, response.Token, 100)
	_, calls["capture"] = transbank.WebpayCapture(ctx, response.Token, "order-1", "1234", 100)
	_, calls["oneclick register"] = transbank.OneclickRegister(ctx, "user", "user@example.com", "http://localhost/return")

	for name, err := range calls {
		var tbk *transbank.Error
		if !errors.Is(err, transbank.ErrServer) || !errors.As(err, &tbk) || tbk.Message != "This endpoint is not emulated." {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestEmulatorEnabledOnProductionFailsStartup(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": string(config.Production), "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
			"TRANSBANK_EMULATOR": "true",
		}),
		Packages: []laravel.Package{transbank.New()},
	})

	if err == nil || !strings.Contains(err.Error(), "transbank: the emulator must be disabled on production") {
		t.Fatalf("err = %v", err)
	}
}

func TestEmulatorDisabledRegistersNothing(t *testing.T) {
	c := newApp(t)

	c.Get("/transbank/emulator").AssertStatus(404)
}
