package transbank_test

import (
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

// redirectApp boots an application with the given failure redirects and a Bare
// route /return (POST and GET) behind transbank.RedirectFailure, plus the named
// route "confirm".
func redirectApp(t *testing.T, redirects ...transbank.FailureRedirect) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{transbank.New(func(cfg *transbank.Config) { cfg.FailureRedirects = redirects })},
		Routes: laravel.Routes{Bare: func(route *routing.Router, _ *config.Config) {
			ok := func(*web.Request) *web.Response { return web.Text("ok") }
			route.Get("/confirm", ok).Name("confirm")
			route.Post("/return", ok).Middleware(transbank.RedirectFailure{Route: "confirm"})
			route.Get("/return", ok).Middleware(transbank.RedirectFailure{Route: "confirm"})
			route.Post("/same", ok).Middleware(transbank.RedirectFailure{})
		}},
	}, laraveltest.Env(noEnv))
}

// post returns a cross-site browser that does not follow redirects, so a test
// sees the redirect itself.
func post(client *laraveltest.Client) *laraveltest.Client {
	return callback(client).WithoutRedirects()
}

func TestFailureRedirectRegistersAPostRoute(t *testing.T) {
	client := redirectApp(t, transbank.FailureRedirect{Path: "/webpay/failure", Destination: "/confirm"})
	post(client).Post("/webpay/failure", url.Values{"token_ws": {"foo"}}).
		AssertStatus(http.StatusSeeOther).AssertRedirect("/confirm?token_ws=foo")
	post(client).Get("/webpay/failure").AssertStatus(http.StatusMethodNotAllowed)
}

func TestFailureRedirectAcceptsAnAlternativeDestinationAndStatus(t *testing.T) {
	client := redirectApp(t, transbank.FailureRedirect{Path: "/a", Destination: "/test"},
		transbank.FailureRedirect{Path: "/b", Destination: "https://example.com/x", Status: http.StatusFound})
	post(client).Post("/a", url.Values{"token_ws": {"foo"}}).AssertRedirect("/test?token_ws=foo")
	post(client).Post("/b", url.Values{"token_ws": {"foo"}}).
		AssertStatus(http.StatusFound).AssertRedirect("https://example.com/x?token_ws=foo")
}

func TestFailureRedirectGoesToTheGetRouteOfTheSamePath(t *testing.T) {
	client := redirectApp(t, transbank.FailureRedirect{Path: "/confirm", Destination: "/confirm"})
	post(client).Post("/confirm", url.Values{"token_ws": {"test"}}).AssertRedirect("/confirm?token_ws=test")
}

func TestFailureRedirectPushesOnlyTheTransbankKeysInOrder(t *testing.T) {
	client := redirectApp(t, transbank.FailureRedirect{Path: "/f", Destination: "/confirm"})
	res := post(client).Post("/f", url.Values{
		"url_webpay": {"u"}, "bar": {"1"}, "token": {"t"}, "TBK_ORDEN_COMPRA": {"o"},
		"TBK_ID_SESION": {"s"}, "quz": {"2"}, "TBK_TOKEN": {"k"}, "token_ws": {"w"}, "TOKEN_WS": {"x"},
	})
	res.AssertRedirect("/confirm?token_ws=w&TBK_TOKEN=k&TBK_ID_SESION=s&TBK_ORDEN_COMPRA=o&token=t&url_webpay=u")
}

func TestFailureRedirectAbortsWithoutAnyTransbankKey(t *testing.T) {
	client := redirectApp(t, transbank.FailureRedirect{Path: "/f", Destination: "/confirm"})
	post(client).Post("/f", url.Values{"bar": {"1"}, "token_ws": {""}}).AssertNotFound()
}

func TestFailureRedirectIgnoresTheSessionAndCSRF(t *testing.T) {
	client := redirectApp(t, transbank.FailureRedirect{Path: "/f", Destination: "/confirm"})
	post(client).
		Post("/f", url.Values{"TBK_TOKEN": {"foo"}}).AssertStatus(http.StatusSeeOther)
}

func TestDestinationWithAQueryKeepsItsQuery(t *testing.T) {
	client := redirectApp(t, transbank.FailureRedirect{Path: "/f", Destination: "/confirm?a=b"})
	post(client).Post("/f", url.Values{"token_ws": {"foo"}}).AssertRedirect("/confirm?a=b&token_ws=foo")
}

func TestZeroValuesAreKept(t *testing.T) {
	client := redirectApp(t, transbank.FailureRedirect{Path: "/f", Destination: "/confirm"})
	post(client).Post("/f", url.Values{"TBK_ORDEN_COMPRA": {"0"}}).AssertRedirect("/confirm?TBK_ORDEN_COMPRA=0")
	post(client).Post("/same", url.Values{"TBK_ORDEN_COMPRA": {"0"}}).AssertRedirect("/same?TBK_ORDEN_COMPRA=0")
}

func TestFailureRedirectEncodesTheValues(t *testing.T) {
	client := redirectApp(t, transbank.FailureRedirect{Path: "/f", Destination: "/confirm"})
	post(client).Post("/f", url.Values{"token": {"a b&c"}}).AssertRedirect("/confirm?token=a+b%26c")
}

func TestStartupRejectsTwoFailureRedirectsWithTheSamePath(t *testing.T) {
	err := start(t, nil, func(cfg *transbank.Config) {
		cfg.FailureRedirects = []transbank.FailureRedirect{{Path: "/f", Destination: "/a"}, {Path: "/f", Destination: "/b"}}
	})
	if err == nil || !strings.Contains(err.Error(), "FailureRedirects[1].Path") {
		t.Fatalf("got %v", err)
	}
}

func TestRedirectFailureRedirectsAPostToTheNamedRoute(t *testing.T) {
	client := redirectApp(t)
	res := post(client).Post("/return", url.Values{
		"token_ws": {"a"}, "TOKEN_WS": {"b"}, "token": {"c"}, "TBK_TOKEN": {"d"},
		"TBK_ID_SESION": {"e"}, "TBK_ORDEN_COMPRA": {"f"}, "url_webpay": {"g"}, "other": {"x"},
	})
	res.AssertStatus(http.StatusSeeOther).
		AssertRedirect("http://example.com/confirm?token_ws=a&TOKEN_WS=b&token=c&TBK_TOKEN=d&TBK_ID_SESION=e&TBK_ORDEN_COMPRA=f&url_webpay=g")
}

func TestRedirectFailureWithoutARouteRedirectsToTheCurrentURL(t *testing.T) {
	client := redirectApp(t)
	post(client).Post("/same", url.Values{"token_ws": {"foo"}}).
		AssertStatus(http.StatusSeeOther).AssertRedirect("/same?token_ws=foo")
}

func TestRedirectFailurePassesOtherMethodsThrough(t *testing.T) {
	client := redirectApp(t)
	post(client).Get("/return?token_ws=foo").AssertOK()
}
