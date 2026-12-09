package transbank_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/laragopher/transbank"
)

const returnToken = "0123456789012345678901234567890123456789012345678901234567890123"

// returnAnswers fakes Transbank for a return request: a GET is a status call,
// and a PUT commits. The token in the URL picks the answer: foo is approved
// with buy order bar, real with buy order real, anything else is rejected.
var returnAnswers = httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
	switch {
	case req.Method == "GET":
		return httpclienttest.JSON(map[string]any{"response_code": 0, "status": "AUTHORIZED", "buy_order": "status-order"})
	case strings.HasSuffix(req.URL, "/foo"):
		return httpclienttest.JSON(map[string]any{"response_code": 0, "status": "AUTHORIZED", "buy_order": "bar"})
	case strings.HasSuffix(req.URL, "/real"):
		return httpclienttest.JSON(map[string]any{"response_code": 0, "status": "AUTHORIZED", "buy_order": "real"})
	}

	return httpclienttest.JSON(map[string]any{"response_code": -1, "status": "FAILED", "buy_order": "bar"})
})

// visit sends a cross-site request to /return, like Transbank's callback, and
// runs fn in the handler with the ReturnRequest. It returns the HTTP fake.
func visit(t *testing.T, query string, fn func(q *transbank.ReturnRequest)) *httpclienttest.Fake {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{transbank.New()},
		Routes: laravel.Routes{Bare: func(route *routing.Router, _ *config.Config) {
			route.Get("/return", func(r *web.Request) *web.Response {
				fn(transbank.NewReturnRequest(r))

				return web.Text("ok")
			})
		}},
	}, laraveltest.Env(noEnv))
	fake := httpclienttest.New(client).PreventStrayRequests().Respond("webpay3gint.transbank.cl/rswebpaytransaction/api/webpay/v1.3/transactions/*", returnAnswers)

	client.NewBrowser().WithHeader("Sec-Fetch-Site", "cross-site").Get("/return?" + query).AssertOK()

	return fake
}

// must returns value, or panics on err: a handler panic is a 500, and the
// visit then fails on AssertOK.
func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}

	return value
}

func TestReturnRequestCommitsTheTransaction(t *testing.T) {
	visit(t, "token_ws=foo", func(q *transbank.ReturnRequest) {
		if got := must(q.Transaction()); got.BuyOrder != "bar" || !got.IsSuccessful() {
			t.Errorf("transaction = %+v", got)
		}
	}).AssertSentCount(1)
}

func TestReturnRequestCommitsOnlyOnce(t *testing.T) {
	visit(t, "token_ws=foo", func(q *transbank.ReturnRequest) {
		first := must(q.Transaction())
		if second := must(q.Transaction()); first != second {
			t.Error("the second call returned another transaction")
		}
	}).AssertSentCount(1)
}

func TestReturnRequestCommitsWhenTheConditionIsTrue(t *testing.T) {
	visit(t, "token_ws=foo", func(q *transbank.ReturnRequest) {
		if must(q.CommitWhen(true)) == nil {
			t.Error("did not commit")
		}
	}).AssertSentCount(1)
}

func TestReturnRequestCommitsWhenTheFuncIsTrueUsingTheStatus(t *testing.T) {
	fake := visit(t, "token_ws=foo", func(q *transbank.ReturnRequest) {
		got := must(q.CommitWhenFunc(func(status *transbank.Transaction) bool { return status.BuyOrder == "status-order" }))
		if got == nil || got.BuyOrder != "bar" {
			t.Errorf("transaction = %+v", got)
		}
	})
	fake.AssertSentCount(2)
}

func TestReturnRequestDoesNotCommitWhenTheConditionIsFalse(t *testing.T) {
	visit(t, "token_ws=foo", func(q *transbank.ReturnRequest) {
		if must(q.CommitWhen(false)) != nil {
			t.Error("committed")
		}
	}).AssertNothingSent()
}

func TestReturnRequestDoesNotCommitWhenTheFuncIsFalseUsingTheStatus(t *testing.T) {
	visit(t, "token_ws=foo", func(q *transbank.ReturnRequest) {
		if must(q.CommitWhenFunc(func(*transbank.Transaction) bool { return false })) != nil {
			t.Error("committed")
		}
	}).AssertSentCount(1) // only the status call
}

func TestReturnRequestCommitsUnlessTheConditionIsTrue(t *testing.T) {
	visit(t, "token_ws=foo", func(q *transbank.ReturnRequest) {
		if must(q.CommitUnless(false)) == nil {
			t.Error("did not commit")
		}
	}).AssertSentCount(1)
}

func TestReturnRequestCommitsUnlessTheFuncIsTrueUsingTheStatus(t *testing.T) {
	visit(t, "token_ws=foo", func(q *transbank.ReturnRequest) {
		got := must(q.CommitUnlessFunc(func(status *transbank.Transaction) bool { return status.BuyOrder != "status-order" }))
		if got == nil {
			t.Error("did not commit")
		}
	}).AssertSentCount(2)
}

func TestReturnRequestDoesNotCommitUnlessTheConditionIsTrue(t *testing.T) {
	visit(t, "token_ws=foo", func(q *transbank.ReturnRequest) {
		if must(q.CommitUnless(true)) != nil {
			t.Error("committed")
		}
	}).AssertNothingSent()
}

func TestReturnRequestDoesNotCommitUnlessTheFuncIsTrueUsingTheStatus(t *testing.T) {
	visit(t, "token_ws=foo", func(q *transbank.ReturnRequest) {
		if must(q.CommitUnlessFunc(func(*transbank.Transaction) bool { return true })) != nil {
			t.Error("committed")
		}
	}).AssertSentCount(1)
}

func TestReturnRequestChecksTheTransactionIsSuccessful(t *testing.T) {
	for query, want := range map[string]bool{"token_ws=foo": true, "token_ws=bar": false, "TBK_TOKEN=baz": false, "": false} {
		fake := visit(t, query, func(q *transbank.ReturnRequest) {
			if got := must(q.IsSuccessful()); got != want {
				t.Errorf("%q: IsSuccessful = %v", query, got)
			}
		})
		if strings.Contains(query, "TBK_TOKEN") || query == "" {
			fake.AssertNothingSent()
		}
	}
}

func TestReturnRequestChecksIfTheRequestIsAnError(t *testing.T) {
	for query, want := range map[string]bool{"": true, "TBK_TOKEN=baz": true, "token_ws=foo": false, "TBK_TOKEN=a&token_ws=b": true} {
		visit(t, query, func(q *transbank.ReturnRequest) {
			if q.IsError() != want {
				t.Errorf("%q: IsError = %v", query, q.IsError())
			}
		})
	}
}

func TestReturnRequestBuyOrderComesFromTheCommittedTransaction(t *testing.T) {
	visit(t, "token_ws=foo", func(q *transbank.ReturnRequest) {
		if got := must(q.BuyOrder()); got != "bar" {
			t.Errorf("BuyOrder = %q", got)
		}
	}).AssertSentCount(1)
}

func TestReturnRequestBuyOrderOfAnErrorRequestIsTheInput(t *testing.T) {
	visit(t, "TBK_TOKEN=foo&TBK_ORDEN_COMPRA=bar", func(q *transbank.ReturnRequest) {
		if got := must(q.BuyOrder()); got != "bar" {
			t.Errorf("BuyOrder = %q", got)
		}
	}).AssertNothingSent()
}

func TestReturnRequestIgnoresAForgedBuyOrder(t *testing.T) {
	visit(t, "token_ws=real&TBK_ORDEN_COMPRA=attacker", func(q *transbank.ReturnRequest) {
		if got := must(q.BuyOrder()); got != "real" {
			t.Errorf("BuyOrder = %q", got)
		}
	}).AssertSentCount(1)
}

func TestReturnRequestBuyOrderOfAnErrorRequestNeverCommits(t *testing.T) {
	visit(t, "TBK_TOKEN=foo&TBK_ORDEN_COMPRA=victim", func(q *transbank.ReturnRequest) {
		if got := must(q.BuyOrder()); got != "victim" {
			t.Errorf("BuyOrder = %q", got)
		}
	}).AssertNothingSent()
}

func TestErrorRequestNeverCommits(t *testing.T) {
	visit(t, "TBK_TOKEN=foo", func(q *transbank.ReturnRequest) {
		if _, err := q.Transaction(); !errors.Is(err, transbank.ErrNoToken) {
			t.Errorf("Transaction error = %v", err)
		}
		if _, err := q.CommitWhenFunc(func(*transbank.Transaction) bool { return true }); !errors.Is(err, transbank.ErrNoToken) {
			t.Errorf("CommitWhenFunc error = %v", err)
		}
	}).AssertNothingSent()
}

func TestTokenVariantsBehaveLikeTokenWs(t *testing.T) {
	for _, key := range []string{"token_ws", "TOKEN_WS", "token"} {
		visit(t, key+"=foo", func(q *transbank.ReturnRequest) {
			if q.IsError() || !must(q.IsSuccessful()) || must(q.BuyOrder()) != "bar" {
				t.Errorf("%s does not behave like token_ws", key)
			}
		})
	}
}

func TestTokenPrecedenceIsTokenWsThenTokenWsUpperThenTokenThenTbkToken(t *testing.T) {
	cases := []struct{ query, want string }{
		{"TBK_TOKEN=d&token=c&TOKEN_WS=b&token_ws=a", "a"},
		{"TBK_TOKEN=d&token=c&TOKEN_WS=b", "b"},
		{"TBK_TOKEN=d&token=c", "c"},
		{"TBK_TOKEN=d", "d"},
	}
	for _, c := range cases {
		visit(t, c.query, func(q *transbank.ReturnRequest) {
			if got, ok := q.Token(); !ok || got != c.want {
				t.Errorf("%q: Token = %q, %v", c.query, got, ok)
			}
		})
	}
}

func TestTokenReturnsFalseWhenAbsent(t *testing.T) {
	visit(t, "foo=bar", func(q *transbank.ReturnRequest) {
		if got, ok := q.Token(); ok || got != "" {
			t.Errorf("Token = %q, %v", got, ok)
		}
	})
}

func TestReturnRequestReadsTheFormBody(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{transbank.New()},
		Routes: laravel.Routes{Bare: func(route *routing.Router, _ *config.Config) {
			route.Post("/return", func(r *web.Request) *web.Response {
				got, _ := transbank.NewReturnRequest(r).Token()

				return web.Text(got)
			})
		}},
	}, laraveltest.Env(noEnv))

	res := client.NewBrowser().WithHeader("Sec-Fetch-Site", "cross-site").Post("/return", url.Values{"token_ws": {"foo"}})

	if res.AssertOK(); res.Body != "foo" {
		t.Fatalf("body = %q", res.Body)
	}
}

func TestReturnRequestValidates(t *testing.T) {
	long := returnToken
	cases := []struct {
		name  string
		query string
		want  map[string]string // nil means valid
	}{
		{"valid token_ws", "token_ws=" + long, nil},
		{"valid TOKEN_WS", "TOKEN_WS=" + long, nil},
		{"valid token", "token=" + long, nil},
		{"valid error pair", "TBK_TOKEN=" + long + "&TBK_ORDEN_COMPRA=foo", nil},
		{"nothing", "", map[string]string{"token_ws": "required", "TOKEN_WS": "required", "token": "required"}},
		{"short token_ws", "token_ws=foo", map[string]string{"token_ws": "size:64"}},
		{"short TOKEN_WS", "TOKEN_WS=foo", map[string]string{"TOKEN_WS": "size:64"}},
		{"short token", "token=foo", map[string]string{"token": "size:64"}},
		{"short TBK_TOKEN", "TBK_TOKEN=foo&TBK_ORDEN_COMPRA=bar", map[string]string{"TBK_TOKEN": "size:64"}},
		{"TBK_TOKEN without order", "TBK_TOKEN=" + long, map[string]string{"TBK_ORDEN_COMPRA": "required"}},
		{"order without TBK_TOKEN", "TBK_ORDEN_COMPRA=bar", map[string]string{"TBK_TOKEN": "required", "token_ws": "required", "TOKEN_WS": "required", "token": "required"}},
	}
	for _, c := range cases {
		visit(t, c.query, func(q *transbank.ReturnRequest) {
			err := q.Validate()
			if c.want == nil {
				if err != nil {
					t.Errorf("%s: %v", c.name, err)
				}

				return
			}
			var invalid *transbank.ReturnError
			if !errors.Is(err, transbank.ErrInvalidReturn) || !errors.As(err, &invalid) {
				t.Errorf("%s: error = %v", c.name, err)

				return
			}
			if len(invalid.Fields) != len(c.want) {
				t.Errorf("%s: fields = %v, want %v", c.name, invalid.Fields, c.want)
			}
			for field, rule := range c.want {
				if invalid.Fields[field] != rule {
					t.Errorf("%s: fields = %v, want %v", c.name, invalid.Fields, c.want)
				}
			}
		}).AssertNothingSent()
	}
}
