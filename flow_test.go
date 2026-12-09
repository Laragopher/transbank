package transbank_test

import (
	"errors"
	"net/url"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/laragopher/transbank"
)

// flowApp boots an application with protection on, a Web route /create that
// starts a payment, and the same return handler twice: /return on a Bare route
// and /return-web on a Web route, both behind Protect. Transbank is faked.
func flowApp(t *testing.T) (*laraveltest.Client, *httpclienttest.Fake) {
	t.Helper()
	commit := func(r *web.Request) *web.Response {
		transaction, err := transbank.NewReturnRequest(r).Transaction()
		if err != nil {
			panic(err)
		}

		return web.Text(transaction.BuyOrder)
	}
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{transbank.New(protectOn)},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/create", func(r *web.Request) *web.Response {
					response, err := transbank.WebpayCreate(r, "flow-order", 100, "http://app.test/return")
					if err != nil {
						panic(err)
					}

					return web.Text(response.Token)
				})
				route.Post("/return-web", commit).Middleware(transbank.Protect{})
			},
			Bare: func(route *routing.Router, _ *config.Config) {
				route.Post("/return", commit).Middleware(transbank.Protect{})
			},
		},
	}, laraveltest.Env(noEnv))
	fake := httpclienttest.New(client).PreventStrayRequests().Respond("webpay3gint.transbank.cl/*", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		if req.Method == "POST" {
			return httpclienttest.JSON(map[string]any{"token": returnToken, "url": "https://webpay3g.transbank.cl/webpayserver/initTransaction"})
		}

		return httpclienttest.JSON(map[string]any{"response_code": 0, "status": "AUTHORIZED", "buy_order": "flow-order"})
	}))

	return client, fake
}

func TestCrossSiteReturnFlow(t *testing.T) {
	client, fake := flowApp(t)
	client.Get("/create").AssertOK().AssertSee(returnToken)

	form := url.Values{"token_ws": {returnToken}}
	callback(client).Post("/return", form).AssertOK().AssertSee("flow-order")
	callback(client).Post("/return", form).AssertNotFound()

	fake.AssertSentCount(2) // one create and one commit
	fake.AssertSent(func(req *httpclienttest.Request) bool { return req.Method == "PUT" })
}

func TestCrossSitePostToAWebRouteIsRejected(t *testing.T) {
	client, _ := flowApp(t)
	client.Get("/create").AssertOK()

	res := callback(client).Post("/return-web", url.Values{"token_ws": {returnToken}}).AssertForbidden()
	if !errors.Is(res.Cause, middleware.ErrCSRFTokenMismatch) {
		t.Fatalf("cause = %v, want middleware.ErrCSRFTokenMismatch", res.Cause)
	}
}
