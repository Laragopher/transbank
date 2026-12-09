package transbank

import (
	"context"
	"net/http"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/web"
)

// protectTTL is how long a saved token stays valid.
const protectTTL = 300 * time.Second

// protectKey returns the cache key that holds a token: the prefix, "|" and the
// token. [Protect] and the listener share it, so they never disagree.
func protectKey(cfg Config, token string) string {
	return cfg.Protect.Prefix + "|" + token
}

// protectCache returns the cache store the tokens live in: the configured
// store, or the default cache when none is configured. It panics when the
// named store does not exist, like [cache.Use].
func protectCache(ctx context.Context, cfg Config) *cache.Cache {
	if cfg.Protect.Store != "" {
		return cache.Use(cfg.Protect.Store)
	}

	return cache.From(ctx)
}

// saveToken stores the token so [Protect] lets one request through with it.
func saveToken(ctx context.Context, token string) error {
	cfg := From(ctx)

	return protectCache(ctx, cfg).Put(ctx, protectKey(cfg, token), true, protectTTL)
}

// registerProtect installs the listeners that save the token of every created
// Webpay transaction and started Oneclick registration, only when protection
// is enabled.
func registerProtect(app *laravel.Registrar, cfg Config) {
	if !cfg.Protect.Enabled {
		return
	}
	app.Listeners(
		laravel.Listen(func(ctx context.Context, event TransactionCreated) error {
			return saveToken(ctx, event.Response.Token)
		}),
		laravel.Listen(func(ctx context.Context, event RegistrationStarted) error {
			return saveToken(ctx, event.Response.Token)
		}),
	)
}

// consumeToken spends a saved token and reports whether this caller was the
// one that did. It uses CompareAndSwap, not Pull: Pull is Get then Forget, so
// two requests could both read the token. Only one caller wins the swap.
func consumeToken(ctx context.Context, cfg Config, token string) (bool, error) {
	store := protectCache(ctx, cfg)
	key := protectKey(cfg, token)

	won, err := store.CompareAndSwap(ctx, key, true, false, protectTTL)
	if err != nil || !won {
		return false, err
	}

	return true, store.Forget(ctx, key)
}

// Protect is a [web.Middleware] for the route Transbank sends the customer
// back to. It answers 404 when the request has no token. With
// Config.Protect.Enabled it also answers 404 unless the token was saved by the
// SDK, and it consumes the token, so each one passes once.
type Protect struct{}

// Handle runs next when the request carries a valid, unused token, and answers
// 404 otherwise. A cache failure is a 500.
func (Protect) Handle(r *web.Request, next web.Next) *web.Response {
	token, ok := tokenFrom(r)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	cfg := From(r)
	if !cfg.Protect.Enabled {
		return next(r)
	}
	won, err := consumeToken(r, cfg, token)
	if err != nil {
		return web.Fail(err)
	}
	if !won {
		return web.Abort(http.StatusNotFound)
	}

	return next(r)
}
