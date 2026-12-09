package transbank_test

import (
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/laragopher/transbank"
)

// flowEmulator boots an application with the emulator on, a Web route
// /create that starts a payment of the given order and amount, and a Bare
// route /return that answers "<buy order> <status> <amount>" for the return.
func flowEmulator(t *testing.T, buyOrder string, amount int64) *laraveltest.Client {
	t.Helper()
	env := maps.Clone(noEnv)
	env["TRANSBANK_EMULATOR"] = "true"

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{transbank.New()},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/create", func(r *web.Request) *web.Response {
					response, err := transbank.WebpayCreate(r, buyOrder, amount, "http://localhost/return")
					if err != nil {
						panic(err)
					}

					return web.Text(response.String())
				})
			},
			Bare: func(route *routing.Router, _ *config.Config) {
				route.Get("/return", func(r *web.Request) *web.Response {
					request := transbank.NewReturnRequest(r)
					order, err := request.BuyOrder()
					if err != nil {
						panic(err)
					}
					if request.IsError() {
						return web.Text(order + " error")
					}
					transaction, err := request.Transaction()
					if err != nil {
						panic(err)
					}

					return web.Text(fmt.Sprintf("%s %s %d", order, transaction.Status, transaction.Amount))
				})
			},
		},
	}, laraveltest.Env(env)).WithoutRedirects()
}

// pay creates the payment, opens the emulator page, submits the form with the
// given options and returns the path and query of the redirect to the app.
func pay(t *testing.T, client *laraveltest.Client, options url.Values) string {
	t.Helper()
	pageURL := client.Get("/create").AssertOK().Body
	page, err := url.Parse(pageURL)
	if err != nil {
		t.Fatal(err)
	}
	client.Get(page.RequestURI()).AssertOK().AssertSee("Webpay")

	form := url.Values{"token_ws": {page.Query().Get("token_ws")}}
	maps.Copy(form, options)
	location := client.Post(page.Path, form).AssertStatus(http.StatusSeeOther).Header.Get("Location")

	return strings.TrimPrefix(location, "http://localhost")
}

func TestEmulatorEndToEnd(t *testing.T) {
	client := flowEmulator(t, "order-1", 1000)
	returned := pay(t, client, url.Values{"result": {"approve"}})
	client.Get(returned).AssertOK().AssertSee("order-1 AUTHORIZED 1000")
}

func TestForgedBuyOrderDoesNotOverrideTheCommittedTransaction(t *testing.T) {
	client := flowEmulator(t, "ORDER-ATTACKER", 1000)
	returned := pay(t, client, url.Values{"result": {"approve"}})
	client.Get(returned + "&TBK_ORDEN_COMPRA=ORDER-VICTIM").AssertOK().
		AssertSee("ORDER-ATTACKER AUTHORIZED").AssertDontSee("ORDER-VICTIM")
}

func TestFailedReturnBuyOrderIsTheOnlyClientSuppliedSource(t *testing.T) {
	client := flowEmulator(t, "ORDER-ATTACKER", 1000)
	client.Get("/return?TBK_TOKEN=" + strings.Repeat("a", 64) + "&TBK_ORDEN_COMPRA=ORDER-VICTIM").AssertOK().
		AssertSee("ORDER-VICTIM error")
}
