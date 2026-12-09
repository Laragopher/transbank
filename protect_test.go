package transbank_test

import (
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/event"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/laragopher/transbank"
)

// storePackage registers the cache store "foo", a custom store a test can
// select with Config.Protect.Store.
type storePackage struct{}

func (storePackage) Register(app *laravel.Registrar) error {
	app.CacheStore("foo", cache.NewMemoryStore())

	return nil
}

// protectedApp boots an application with a Bare route /confirm (GET and POST)
// behind transbank.Protect, and returns the client.
func protectedApp(t *testing.T, configure ...func(*transbank.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{storePackage{}, transbank.New(configure...)},
		Routes: laravel.Routes{Bare: func(route *routing.Router, _ *config.Config) {
			handler := func(*web.Request) *web.Response { return web.Text("ok") }
			route.Get("/confirm", handler).Middleware(transbank.Protect{})
			route.Post("/confirm", handler).Middleware(transbank.Protect{})
		}},
	}, laraveltest.Env(noEnv))
}

func protectOn(cfg *transbank.Config) { cfg.Protect.Enabled = true }

// callback sends a cross-site request, like Transbank's callback.
func callback(client *laraveltest.Client) *laraveltest.Client {
	return client.NewBrowser().WithHeader("Sec-Fetch-Site", "cross-site")
}

func TestProtectAbortsWhenTheTokenIsAbsent(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		client := protectedApp(t, func(cfg *transbank.Config) { cfg.Protect.Enabled = enabled })
		callback(client).Get("/confirm").AssertNotFound()
		callback(client).Post("/confirm", url.Values{}).AssertNotFound()
	}
}

func TestProtectAcceptsAnyTokenWhenProtectionIsOff(t *testing.T) {
	client := protectedApp(t)
	callback(client).Get("/confirm?token_ws=foo").AssertOK()
	callback(client).Post("/confirm", url.Values{"token_ws": {"foo"}}).AssertOK()
}

func TestProtectAbortsWhenTheTokenWasNotSaved(t *testing.T) {
	client := protectedApp(t, protectOn)
	callback(client).Get("/confirm?token_ws=foo").AssertNotFound()
	callback(client).Post("/confirm", url.Values{"token_ws": {"foo"}}).AssertNotFound()
}

func TestProtectAcceptsASavedTokenOnce(t *testing.T) {
	client := protectedApp(t, protectOn)
	ctx := client.Context()
	for _, token := range []string{"foo", "bar"} {
		if err := cache.Put(ctx, "transbank|token|"+token, true, 5*time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	callback(client).Get("/confirm?token_ws=foo").AssertOK()
	callback(client).Get("/confirm?token_ws=foo").AssertNotFound()
	callback(client).Post("/confirm", url.Values{"token_ws": {"bar"}}).AssertOK()
	callback(client).Post("/confirm", url.Values{"token_ws": {"bar"}}).AssertNotFound()
}

func TestProtectReadsEveryTokenName(t *testing.T) {
	for _, name := range []string{"token_ws", "TOKEN_WS", "TBK_TOKEN", "token"} {
		client := protectedApp(t, protectOn)
		if err := cache.Put(client.Context(), "transbank|token|foo", true, 5*time.Minute); err != nil {
			t.Fatal(err)
		}
		callback(client).Get("/confirm?" + name + "=foo").AssertOK()
		callback(client).Get("/confirm?" + name + "=foo").AssertNotFound()
	}
}

func TestProtectUsesTheCustomStore(t *testing.T) {
	client := protectedApp(t, protectOn, func(cfg *transbank.Config) { cfg.Protect.Store = "foo" })
	if err := cache.Put(client.Context(), "transbank|token|foo", true, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	callback(client).Get("/confirm?token_ws=foo").AssertNotFound() // the default store has no key
	if err := cache.Use("foo").Put(client.Context(), "transbank|token|foo", true, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	callback(client).Get("/confirm?token_ws=foo").AssertOK()
	callback(client).Get("/confirm?token_ws=foo").AssertNotFound()
}

func TestProtectUsesTheCustomPrefix(t *testing.T) {
	client := protectedApp(t, protectOn, func(cfg *transbank.Config) { cfg.Protect.Prefix = "foo" })
	if err := cache.Put(client.Context(), "transbank|token|bar", true, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	callback(client).Get("/confirm?token_ws=bar").AssertNotFound() // wrong prefix
	if err := cache.Put(client.Context(), "foo|bar", true, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	callback(client).Get("/confirm?token_ws=bar").AssertOK()
}

// TestProtectAcceptsTheTokenOfTbkTokenAndTokenWsAlike proves one precedence for
// the middleware and ReturnRequest (B5): TOKEN_WS is read, and token_ws wins.
func TestProtectAcceptsTheTokenOfTbkTokenAndTokenWsAlike(t *testing.T) {
	client := protectedApp(t, protectOn)
	if err := cache.Put(client.Context(), "transbank|token|a", true, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	// token_ws=b is not saved and wins over TBK_TOKEN=a.
	callback(client).Get("/confirm?token_ws=b&TBK_TOKEN=a").AssertNotFound()
	callback(client).Get("/confirm?TBK_TOKEN=a").AssertOK()
}

func TestProtectAcceptsEachTokenOnceUnderConcurrency(t *testing.T) {
	client := protectedApp(t, protectOn)
	if err := cache.Put(client.Context(), "transbank|token|foo", true, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var ok, notFound atomic.Int32
	for range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch callback(client).Get("/confirm?token_ws=foo").Status {
			case http.StatusOK:
				ok.Add(1)
			case http.StatusNotFound:
				notFound.Add(1)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 || notFound.Load() != 99 {
		t.Errorf("200s = %d, 404s = %d; want 1 and 99", ok.Load(), notFound.Load())
	}
}

// created are the two events that carry a token to save.
var created = map[string]func(token string) any{
	"TransactionCreated": func(token string) any {
		return transbank.TransactionCreated{Response: transbank.Response{Token: token}}
	},
	"RegistrationStarted": func(token string) any {
		return transbank.RegistrationStarted{Response: transbank.Response{Token: token}}
	},
}

func TestListenerSavesTheTokenOfEachEvent(t *testing.T) {
	for name, build := range created {
		t.Run(name, func(t *testing.T) {
			client := newApp(t, protectOn)
			ctx := client.Context()
			if err := event.Dispatch(ctx, build("test_token")); err != nil {
				t.Fatal(err)
			}
			if _, ok, _ := cache.Get[bool](ctx, "transbank|token|test_token"); !ok {
				t.Fatal("the token was not saved")
			}
			client.Travel(299 * time.Second)
			if _, ok, _ := cache.Get[bool](ctx, "transbank|token|test_token"); !ok {
				t.Error("the token expired before 300 seconds")
			}
			client.Travel(2 * time.Second)
			if _, ok, _ := cache.Get[bool](ctx, "transbank|token|test_token"); ok {
				t.Error("the token outlived 300 seconds")
			}
		})
	}
}

func TestListenerUsesTheCustomStore(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{storePackage{}, transbank.New(protectOn, func(cfg *transbank.Config) { cfg.Protect.Store = "foo" })},
	}, laraveltest.Env(noEnv))
	ctx := client.Context()
	if err := event.Dispatch(ctx, created["TransactionCreated"]("test_token")); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := cache.Use("foo").Get[bool](ctx, "transbank|token|test_token"); !ok {
		t.Error("the token is not in the custom store")
	}
	if _, ok, _ := cache.Get[bool](ctx, "transbank|token|test_token"); ok {
		t.Error("the token is in the default store")
	}
}

func TestListenerUsesTheCustomPrefix(t *testing.T) {
	client := newApp(t, protectOn, func(cfg *transbank.Config) { cfg.Protect.Prefix = "foo" })
	if err := event.Dispatch(client.Context(), created["RegistrationStarted"]("test_token")); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := cache.Get[bool](client.Context(), "foo|test_token"); !ok {
		t.Error("the token is not under the custom prefix")
	}
}

func TestNoListenerWhenProtectIsDisabled(t *testing.T) {
	client := newApp(t)
	if err := event.Dispatch(client.Context(), created["TransactionCreated"]("test_token")); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := cache.Get[bool](client.Context(), "transbank|token|test_token"); ok {
		t.Error("the token was saved with protection disabled")
	}
}
