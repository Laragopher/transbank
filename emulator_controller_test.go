package transbank_test

import (
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/cache"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/laragopher/transbank"
)

// seededEmulator boots an application with the emulator on and the PHP seed
// transaction stored under the token test-token. The client does not follow
// redirects, so a test sees the Location.
func seededEmulator(t *testing.T) *laraveltest.Client {
	t.Helper()
	client := newAppEnv(t, map[string]string{"TRANSBANK_EMULATOR": "true"}).WithoutRedirects()
	err := transbank.SaveEmulatorEntry(client.Context(), "test-token", transbank.EmulatorEntry{
		Amount: 1000, BuyOrder: "buy-order-1", SessionID: "session-1", ReturnURL: "http://localhost/return",
	})
	if err != nil {
		t.Fatal(err)
	}

	return client
}

// submit posts the emulator form with the seed token and the given options.
func submit(client *laraveltest.Client, options map[string]string) *webtest.Response {
	form := url.Values{"token_ws": {"test-token"}}
	for key, value := range options {
		form.Set(key, value)
	}

	return client.Post("/transbank/emulator", form).AssertStatus(http.StatusSeeOther)
}

func TestEmulatorPageShowsTheTokenAmountBuyOrderAndResults(t *testing.T) {
	client := seededEmulator(t)
	client.Get("/transbank/emulator?token_ws=test-token").AssertOK().
		AssertSee("test-token").AssertSee("$1.000").AssertSee("buy-order-1").
		AssertSee("Approved").AssertSee("Rejected").AssertSee("Aborted by the user").AssertSee("Failed (form error)")
}

func TestEmulatorPagesAreEnglishOnly(t *testing.T) {
	client := seededEmulator(t)
	client.Get("/transbank/emulator?token_ws=test-token").AssertOK().
		AssertSee("Webpay").AssertSee("Local emulator").AssertSee("EMULATOR").
		AssertSee("You are paying at:").AssertSee("Amount to pay:").AssertSee("Buy order").
		AssertSee("Select the result of the transaction:").AssertSee("Return parameters (optional)").
		AssertSee("Return method").AssertSee("As Transbank (GET)").AssertSee("Token parameter name").
		AssertSee("TBK_* variables").AssertSee("Depends on the result").AssertSee("Include all").
		AssertSee("Do not include").AssertSee("Pay").
		AssertSee("This is a local emulator, not the real Transbank. No money was charged.").
		AssertDontSee("Emulador").AssertDontSee("Aprobada")
}

func TestEmulatorPageOfAnUnknownTokenIsNotFound(t *testing.T) {
	seededEmulator(t).Get("/transbank/emulator?token_ws=nope").AssertNotFound()
}

func TestEmulatorSubmitOfAnUnknownTokenIsNotFound(t *testing.T) {
	seededEmulator(t).Post("/transbank/emulator", url.Values{"token_ws": {"nope"}}).AssertNotFound()
}

func TestEmulatorSubmitRedirectsWithTheTokenAndStoresTheOptions(t *testing.T) {
	for _, result := range []string{"approve", "reject"} {
		client := seededEmulator(t)
		submit(client, map[string]string{"result": result}).AssertRedirect("http://localhost/return?token_ws=test-token")

		entry, found, err := cache.Get[transbank.EmulatorEntry](client.Context(), "transbank|emulator|test-token")
		if err != nil || !found {
			t.Fatalf("entry: found %v, err %v", found, err)
		}
		if entry.Result != result || entry.ReturnMethod != "auto" || entry.TokenKey != "auto" || entry.TBK != "auto" {
			t.Fatalf("stored options = %+v", entry)
		}
	}
}

func TestEmulatorSubmitAbortReturnsTheTBKVariables(t *testing.T) {
	submit(seededEmulator(t), map[string]string{"result": "abort"}).
		AssertRedirect("http://localhost/return?TBK_TOKEN=test-token&TBK_ORDEN_COMPRA=buy-order-1&TBK_ID_SESION=session-1")
}

func TestEmulatorSubmitFailReturnsTheTokenAndTheTBKVariables(t *testing.T) {
	submit(seededEmulator(t), map[string]string{"result": "fail"}).
		AssertRedirect("http://localhost/return?token_ws=test-token&TBK_TOKEN=test-token&TBK_ORDEN_COMPRA=buy-order-1&TBK_ID_SESION=session-1")
}

func TestEmulatorSubmitFallsBackToTheDefaultsOnInvalidValues(t *testing.T) {
	submit(seededEmulator(t), map[string]string{"result": "quz", "method": "quz", "token_key": "quz", "tbk": "quz"}).
		AssertRedirect("http://localhost/return?token_ws=test-token")
}

func TestEmulatorSubmitCanForceThePostMethod(t *testing.T) {
	client := seededEmulator(t)
	client.Post("/transbank/emulator", url.Values{"token_ws": {"test-token"}, "result": {"abort"}, "method": {"post"}}).
		AssertOK().
		AssertSeeHTML(`action="http://localhost/return"`).
		AssertSeeHTML(`name="TBK_TOKEN" value="test-token"`).
		AssertSeeHTML(`name="TBK_ORDEN_COMPRA" value="buy-order-1"`).
		AssertSeeHTML(`name="TBK_ID_SESION" value="session-1"`)
}

func TestEmulatorSubmitCanForceTheTokenParameterName(t *testing.T) {
	for _, key := range []string{"token_ws", "TOKEN_WS", "token"} {
		submit(seededEmulator(t), map[string]string{"result": "reject", "token_key": key}).
			AssertRedirect("http://localhost/return?" + key + "=test-token")
	}
}

func TestEmulatorSubmitCanIncludeAllTheTBKVariables(t *testing.T) {
	submit(seededEmulator(t), map[string]string{"result": "approve", "tbk": "all"}).
		AssertRedirect("http://localhost/return?token_ws=test-token&TBK_TOKEN=test-token&TBK_ORDEN_COMPRA=buy-order-1&TBK_ID_SESION=session-1")
}

func TestEmulatorSubmitCanExcludeTheTBKVariables(t *testing.T) {
	submit(seededEmulator(t), map[string]string{"result": "abort", "tbk": "none"}).
		AssertRedirect("http://localhost/return?TBK_TOKEN=test-token")
}
