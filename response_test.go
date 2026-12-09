package transbank_test

import (
	"net/http"
	"testing"

	"github.com/laragopher/transbank"
)

func TestResponseTransformsIntoWebpayURL(t *testing.T) {
	response := transbank.Response{Token: "foo", URL: "https://api.tbk.cl/transaction", TokenName: transbank.WebpayTokenName}

	if got := response.String(); got != "https://api.tbk.cl/transaction?token_ws=foo" {
		t.Fatalf("got %s", got)
	}
}

func TestResponseTransformsIntoRedirect(t *testing.T) {
	response := transbank.Response{Token: "foo", URL: "https://api.tbk.cl/transaction", TokenName: transbank.WebpayTokenName}

	redirect := response.Redirect()
	if redirect.Status != http.StatusFound || redirect.Header.Get("Location") != response.String() {
		t.Fatalf("got %d %s", redirect.Status, redirect.Header.Get("Location"))
	}
}

func TestResponseChangesTokenKeyName(t *testing.T) {
	response := transbank.Response{Token: "foo", URL: "https://api.tbk.cl/", TokenName: "bar"}

	if got := response.String(); got != "https://api.tbk.cl/?bar=foo" {
		t.Fatalf("got %s", got)
	}
}
