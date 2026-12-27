# Transbank

[![Tests](https://github.com/Laragopher/transbank/actions/workflows/tests.yml/badge.svg?branch=0.x)](https://github.com/Laragopher/transbank/actions/workflows/tests.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/laragopher/transbank.svg)](https://pkg.go.dev/github.com/laragopher/transbank)
[![Go Version](https://img.shields.io/github/go-mod/go-version/Laragopher/transbank)](go.mod)
[![License](https://img.shields.io/github/license/Laragopher/transbank)](LICENSE.md)

Easy-to-use Transbank SDK for Laravel Go: Webpay Plus and Oneclick Mall.

```go
import "github.com/laragopher/transbank"

func pay(r *web.Request) *web.Response {
	response, err := transbank.WebpayCreate(r, "pink-teddy-bear", 1990, "https://shop.test/confirm")
	if err != nil {
		return web.Fail(err)
	}

	return response.Redirect()
}

func confirm(r *web.Request) *web.Response {
	payment := transbank.NewReturnRequest(r)

	ok, err := payment.IsSuccessful()
	if err != nil {
		return web.Fail(err)
	}
	if ok {
		return web.Text("Your pink teddy bear is on the way!")
	}

	return web.Text("Your payment failed. Try again!")
}
```

> [!NOTE]
>
> Only Webpay Plus and Oneclick Mall are supported at the moment.

## Keep this package free

[![](https://raw.githubusercontent.com/Laragear/Rut/HEAD/.github/assets/support.png)](https://github.com/sponsors/DarkGhostHunter)

Your support allows me to keep this package free, up-to-date and maintainable. Alternatively, you can **spread the word on social media**.

## Requirements

* Go 1.27 or later
* Laravel Go (`go.laravel.com`) v0.7.0

## Installation

Fire up Go and require it into your project:

```shell
go get github.com/laragopher/transbank
```

Then list the package in your application options:

```go
import (
	laravel "go.laravel.com"

	"github.com/laragopher/transbank"
)

app, err := laravel.New(laravel.Options{
	Packages: []laravel.Package{transbank.New()},
})
```

The package must be registered: every function reads the application from the `context.Context` you give it, so the context must carry the application. A `*web.Request`, the context of a job, listener or command, and `(*laraveltest.Client).Context()` all do.

By default the package starts in the **integration** environment with Transbank's public sandbox credentials, so every transaction is fake.

## Webpay

The functions mimic the [official Transbank SDK](https://www.transbankdevelopers.cl/documentacion/webpay-plus). Amounts are `int64` Chilean pesos (CLP only). The buy order should be a unique string of 26 characters at most, like a ULID.

```go
response, err := transbank.WebpayCreate(ctx, "order-0001", 1990, "https://shop.test/confirm")
```

`WebpayCreate` returns a `*Response` with the `Token`, the `URL` to send the customer to and the `TokenName` (`token_ws`). `String()` joins them as `URL?token_ws=TOKEN`, and `Redirect()` is a redirect `*web.Response` to it:

```go
return response.Redirect()
```

Once the customer comes back, commit the transaction. You rarely call this yourself, since the [return request](#return-request) commits for you:

```go
transaction, err := transbank.WebpayCommit(ctx, token)
```

The other calls follow the same shape:

```go
status, err := transbank.WebpayStatus(ctx, token)
refund, err := transbank.WebpayRefund(ctx, token, 500)
capture, err := transbank.WebpayCapture(ctx, token, "order-0001", "1213", 1990)
```

All of them return a `*Transaction`.

### Refunding a transaction

`WebpayRefund` partially or fully refunds a committed payment. Check the result with `IsSuccessful()`, because Transbank answers with different shapes depending on when the refund is made:

* **Same-day full refund**: `type` is `REVERSED` with no `response_code`. It is successful.
* **Next-day or later refund**: `type` is `NULLIFIED` and `response_code` is `0`. It is successful.
* **Failed refund**: an `error_message`, for example "Amount to refund is bigger than authorized". It is not successful.

```go
refund, err := transbank.WebpayRefund(ctx, token, amount)
if err != nil {
	return err
}
if refund.IsSuccessful() {
	fmt.Println("Refund type:", refund.Type)
} else {
	fmt.Println("Error:", refund.ErrorMessage)
}
```

> [!IMPORTANT]
>
> Do not retry a refund that returned `REVERSED`: it was already applied, and a retry answers "Transaction already REVERSED". For the same reason, refunds and captures are never retried automatically.

## Oneclick

Oneclick registers a card for a user, and then charges it without the customer being present. The calls mimic the [official Transbank SDK](https://www.transbankdevelopers.cl/documentacion/oneclick).

Start a registration, and send the customer to Transbank with the returned `Response`:

```go
response, err := transbank.OneclickRegister(ctx, "jane", "jane@example.com", "https://shop.test/registered")
if err != nil {
	return err
}

return response.Redirect()
```

When the customer comes back with a `TBK_TOKEN`, confirm the registration. The returned `Transaction` has the `TBKUser` you must store, the `CardType` and the masked card number:

```go
transaction, err := transbank.OneclickConfirm(ctx, token)
if err != nil {
	return err
}
if transaction.IsSuccessful() {
	number, _ := transaction.CreditCardNumber()
	fmt.Println(transaction.TBKUser, transaction.CardType, number)
}
```

Charge the card with a list of `Detail`, one per child commerce. `Installments` is omitted from the request when it is `0`:

```go
charge, err := transbank.OneclickCommit(ctx, tbkUser, "jane", "order-0002", []transbank.Detail{
	{
		CommerceCode: transbank.OneclickIntegrationChildKey,
		BuyOrder:     "order-0002-a",
		Amount:       1990,
		Installments: 1,
	},
})
if err != nil {
	return err
}
if charge.IsAllSuccessful() {
	fmt.Println("Every detail was charged.")
}
```

The rest of the calls:

```go
status, err := transbank.OneclickStatus(ctx, "order-0002")
refund, err := transbank.OneclickRefund(ctx, "order-0002", transbank.OneclickIntegrationChildKey, "order-0002-a", 500)
capture, err := transbank.OneclickCapture(ctx, "order-0002", transbank.OneclickIntegrationChildKey, "1213", 500)
err = transbank.OneclickDelete(ctx, tbkUser, "jane")
```

`OneclickDelete` only returns an error, since Transbank answers with an empty body.

## Transactions

`Transaction` is a typed struct, not a dynamic bag of attributes. Fields Transbank did not send keep their zero value. `ResponseCode` is a `*int`, `nil` when absent.

| Method                | Description                                                                                                                      |
|-----------------------|----------------------------------------------------------------------------------------------------------------------------------|
| `IsSuccessful()`      | The transaction was authorized, or the refund was applied. A `"status"` that is not authorized, nullified, reversed, partially nullified or captured is not successful. |
| `IsNotSuccessful()`   | The opposite of `IsSuccessful()`.                                                                                                |
| `HasFailed()`         | The same as `IsNotSuccessful()`.                                                                                                 |
| `CreditCardNumber()`  | The last four digits of the card as an `int`, and whether there was a card number.                                               |

The status values are the constants `StatusAuthorized`, `StatusNullified`, `StatusReversed`, `StatusPartiallyNullified`, `StatusCaptured` and `StatusFailed`.

A Oneclick charge, status, refund or capture returns a `*TransactionDetailed`, which holds a `Details` list of `Transaction`. Each detail without a card gets the card of the parent. `IsAllSuccessful()` is `true` when every detail has a `ResponseCode` of `0`, and `IsNotAllSuccessful()` is its opposite.

`authorization_code` is a `string`, so a code like `000000` keeps its zeros.

## Events

Every call dispatches events with `event.Dispatch(ctx, value)`, and returns the dispatch error. List your listeners in `laravel.Options.Listeners`:

```go
import (
	"context"

	laravel "go.laravel.com"

	"github.com/laragopher/transbank"
)

laravel.Options{
	Packages: []laravel.Package{transbank.New()},
	Listeners: []laravel.Listener{
		laravel.Listen(func(ctx context.Context, event transbank.TransactionCompleted) error {
			fmt.Println(event.Transaction.BuyOrder, event.Transaction.IsSuccessful())

			return nil
		}),
	},
}
```

Every event carries the `Request` (`APIRequest`) that was sent. The "after" events carry the outcome too.

| Call               | Before                          | After                           |
|--------------------|---------------------------------|---------------------------------|
| `WebpayCreate`     | `TransactionCreating`           | `TransactionCreated`            |
| `WebpayCommit`     |                                 | `TransactionCompleted`          |
| `WebpayRefund`     |                                 | `TransactionCompleted`          |
| `WebpayCapture`    |                                 | `TransactionCompleted`          |
| `WebpayStatus`     |                                 |                                 |
| `OneclickRegister` | `RegistrationStarting`          | `RegistrationStarted`           |
| `OneclickConfirm`  | `RegistrationFinishing`         | `RegistrationFinished`          |
| `OneclickDelete`   | `RegistrationDeleting`          | `RegistrationDeleted`           |
| `OneclickCommit`   | `TransactionDetailedCharging`   | `TransactionDetailedCharged`    |
| `OneclickStatus`   | `TransactionDetailedRetrieving` | `TransactionDetailedRetrieved`  |
| `OneclickRefund`   | `TransactionDetailedRefunding`  | `TransactionDetailedRefunded`   |
| `OneclickCapture`  | `TransactionDetailedCapturing`  | `TransactionDetailedCaptured`   |

"Before" events are dispatched before the HTTP call, and "after" events after a successful outcome. `TransactionCompleted` is dispatched after a commit, refund or capture, regardless of the success of the transaction. `TransactionDetailedRetrieving` also carries the `BuyOrder`.

## Errors

Every failed call returns an `*Error`. A `422` answer is not an error: it is returned as a normal response, so your application can read an aborted payment.

```go
transaction, err := transbank.WebpayCommit(ctx, token)

switch {
case errors.Is(err, transbank.ErrClient):
	// Transbank rejected the request (4xx other than 422).
case errors.Is(err, transbank.ErrServer):
	// 5xx, a redirect, or a body that is not JSON.
case errors.Is(err, transbank.ErrNetwork):
	// The connection failed.
case errors.Is(err, transbank.ErrUnknown):
	// Anything else.
}
```

`errors.Is(err, transbank.ErrTransbank)` matches every one of them. Use `errors.As` to read the details:

```go
var failure *transbank.Error
if errors.As(err, &failure) {
	fmt.Println(failure.Kind, failure.Message, failure.Request.Action)

	if failure.Response != nil { // nil for ErrNetwork and ErrUnknown
		fmt.Println(failure.Response.Status)
	}
}
```

The error text is `transbank: ` plus the `Message`, which is the `error_message` Transbank sent, or the raw body when there is none. Configuration and usage mistakes are plain errors that start with `transbank:`.

Failed requests are retried when the connection fails or Transbank answers `5xx`, up to `Config.Attempts` attempts in total. Refunds and captures are never retried.

## Return request

When the customer comes back, Transbank sends a `token_ws` for a payment that was authorized or declined, and `TBK_TOKEN`, `TBK_ORDEN_COMPRA` and `TBK_ID_SESION` for one that was aborted. `ReturnRequest` wraps the request of your return handler, and commits the transaction at most once:

```go
func confirm(r *web.Request) *web.Response {
	payment := transbank.NewReturnRequest(r)

	ok, err := payment.IsSuccessful()
	if err != nil {
		return web.Fail(err)
	}

	order, err := payment.BuyOrder()
	if err != nil {
		return web.Fail(err)
	}
	if ok {
		return web.Text(fmt.Sprintf("Your payment was successful! Follow your order as #%s.", order))
	}

	return web.Text("Your payment failed. Try again!")
}
```

| Method                                  | Description                                                                                                                  |
|-----------------------------------------|------------------------------------------------------------------------------------------------------------------------------|
| `Token()`                               | The token and whether there is one. Precedence: `token_ws`, `TOKEN_WS`, `token`, `TBK_TOKEN`, from the query or the form.   |
| `IsError()`                             | The payment was aborted: there is a `TBK_TOKEN`, or none of `token_ws`, `TOKEN_WS` and `token`.                              |
| `Transaction()`                         | Commits with `WebpayCommit` the first time, and returns the same transaction afterwards. `ErrNoToken` for an error request.  |
| `CommitWhen(cond)`, `CommitUnless(cond)` | Commit depending on a condition. They return `nil, nil` when they do not commit.                                            |
| `CommitWhenFunc(fn)`, `CommitUnlessFunc(fn)` | Ask Transbank for the status with `WebpayStatus`, and commit depending on what `fn` returns for it.                      |
| `IsSuccessful()`                        | The request is not an error and the committed transaction is successful. An error request never commits.                    |
| `BuyOrder()`                            | The buy order of the committed transaction.                                                                                  |
| `Validate()`                            | Checks the inputs, and returns `nil` or a `*ReturnError`, which matches `ErrInvalidReturn`.                                  |

> [!IMPORTANT]
>
> When the payment fails or is aborted, `TBK_ORDEN_COMPRA` and `TBK_ID_SESION` come from the client (the browser), not from Transbank. Anyone can hit your return URL with arbitrary values. For a payment that is not an error, `BuyOrder()` returns the buy order of the committed transaction and never the client input. For an error request it can only return `TBK_ORDEN_COMPRA` as it came, so verify it against your own records before writing anything.

### Validating the return

A user or bot can hit your return URL without a valid token. `Validate()` reports it, and your handler decides what to do:

```go
if err := payment.Validate(); err != nil {
	var invalid *transbank.ReturnError
	if errors.As(err, &invalid) {
		fmt.Println(invalid.Fields) // for example map[token_ws:required]
	}

	return web.Redirect("/payment")
}
```

`Fields` maps each failing input to its rule: `required` or `size:64`.

### Return routes are Bare routes

Transbank may return the customer with a cross-site `POST`. That request carries no `Lax` session cookie, and it has no CSRF token, so a `Web` route would reject it or start a new empty session. Mount the return routes as `Bare` routes (no session, no CSRF):

```go
laravel.Options{
	Packages: []laravel.Package{transbank.New()},
	Routes: laravel.Routes{
		Bare: func(route *routing.Router, _ *config.Config) {
			route.Get("/confirm", confirm)
			route.Post("/confirm", confirm)
		},
	},
}
```

Since a `Bare` route has no session, do not rely on one there. Redirect the customer to a `Web` route with the result, as [the failure redirect](#failure-redirect) does, and read the session there.

## Protect

`Protect` is a `web.Middleware` for the return route. It answers `404` when the request has no Transbank token:

```go
route.Get("/confirm", confirm).Middleware(transbank.Protect{})
```

It reads the token with the same precedence as `ReturnRequest.Token()`.

Enable `Config.Protect.Enabled` to let only requests with a token created by your application in. Each `WebpayCreate` and `OneclickRegister` saves its token in the cache for 300 seconds, and `Protect` **consumes the token once**: the first request with it passes, and any other one with the same token gets `404`.

```go
transbank.New(func(c *transbank.Config) {
	c.Protect.Enabled = true
})
```

The token is consumed with an atomic compare-and-swap, so two concurrent requests never both pass. Because a token is consumed once, a customer who reloads the return page gets a `404`.

## Failure redirect

A failed or aborted payment may come back as a `POST` without cookies. Add a `FailureRedirect` to receive it and redirect the browser to a `GET` page, where the cookies are sent again and your session is back:

```go
transbank.New(func(c *transbank.Config) {
	c.FailureRedirects = []transbank.FailureRedirect{
		{Path: "/webpay/failure", Destination: "/checkout/failed"},
	}
})
```

Each entry registers `POST Path` as a `Bare` route. It answers `404` when the request has none of `token_ws`, `TBK_TOKEN`, `TBK_ID_SESION`, `TBK_ORDEN_COMPRA`, `token` or `url_webpay`. Otherwise it redirects to `Destination` with `303` (or the `Status` of the entry, which is `0` or a `300`-`399` code), adding those inputs that have a value to the query, in that order and URL-encoded. The query joins with `&` when the destination already has one, and the value `0` is kept.

To handle the `POST` on a route of your own, use the `RedirectFailure` middleware. On a `POST` it redirects with `303` to the named route, or to the current URL when `Route` is empty, with the Transbank inputs in the query. Other methods pass through:

```go
route.Post("/confirm", confirm).Middleware(transbank.RedirectFailure{Route: "confirm"})
route.Get("/confirm", confirm).Middleware(transbank.RedirectFailure{Route: "confirm"})
```

## Emulator

When you work on your machine against the real Transbank servers, you may get throttled. The local emulator answers instead of Transbank for both hosts, so no HTTP request leaves your application. Enable it with `TRANSBANK_EMULATOR=true` or in code:

```go
transbank.New(func(c *transbank.Config) {
	c.Emulator.Enabled = true
})
```

After that the whole loop runs locally: `WebpayCreate` returns a token and a local URL, the customer lands on an emulated Webpay page (`GET /transbank/emulator`, named `transbank.emulator.show`), picks the result, and the application commits it. The page path is `Config.Emulator.Path`.

The page shows the amount and buy order, and a select with four results:

* `approve`: the transaction is authorized, like a card with funds.
* `reject`: the transaction is declined, like a card without funds.
* `abort`: the user pressed "Anular compra y volver" on the payment page.
* `fail`: the payment form errored out mid-transaction.

The user is sent back to your return URL like Transbank does:

| Result    | Return                                                         | Commit                        |
|-----------|----------------------------------------------------------------|-------------------------------|
| `approve` | `GET` with `token_ws`                                          | Authorized, `response_code` 0 |
| `reject`  | `GET` with `token_ws`                                          | Failed, `response_code` -1    |
| `abort`   | `GET` with `TBK_TOKEN`, `TBK_ORDEN_COMPRA` and `TBK_ID_SESION` | Refused with a `422`          |
| `fail`    | `GET` with `token_ws` plus the `TBK_*` inputs                  | Refused with a `422`          |

Transbank documents these returns inconsistently, so an optional panel forces the variants: the method (`GET` or `POST`, the latter through an auto-submitted form), the token input (`token_ws`, `TOKEN_WS` or `token`) and the `TBK_*` inputs (all, none or by result). That way you can test your return handler against every flavor.

> [!CAUTION]
>
> Enabling the emulator on production stops the application from starting.

> [!NOTE]
>
> The emulator only handles the Webpay transaction endpoints: create, commit and status. Refunds, captures and every Oneclick endpoint answer `501` with `This endpoint is not emulated.`

## Configuration

`transbank.New()` takes functions that change the package defaults:

```go
transbank.New(func(c *transbank.Config) {
	c.Timeout = 30 * time.Second
})
```

The settings flow in one direction: the package defaults, then the environment, then the functions given to `transbank.New()`, so your code has the last word. The environment is read only for the seven settings that change between production and a developer's machine. A mistake stops the application from starting with an error that starts with `transbank:` and names the setting.

| Field                    | Source                                      | Default                                                              | Description                                                                                                        |
|--------------------------|---------------------------------------------|----------------------------------------------------------------------|--------------------------------------------------------------------------------------------------------------------|
| `Environment`            | `TRANSBANK_ENV`                             | `EnvironmentIntegration`                                             | `integration` or `production`, in any case. Any other text stops the application from starting.                    |
| `Timeout`                | code only                                   | `10 * time.Second`                                                   | How long a request to Transbank may take. Must be greater than zero.                                               |
| `Attempts`               | code only                                   | `3`                                                                  | The total number of attempts of a retried request, like Laravel's `retry(3)`. At least `1`.                        |
| `Webpay.Key`             | `WEBPAY_KEY`                                | `WebpayIntegrationKey` (`597055555532`)                              | The Webpay Plus commerce code.                                                                                     |
| `Webpay.Secret`          | `WEBPAY_SECRET`                             | `IntegrationSecret`                                                  | The Webpay Plus API secret.                                                                                        |
| `Oneclick.Key`           | `ONECLICK_KEY`                              | `OneclickIntegrationKey` (`597055555541`)                            | The Oneclick Mall commerce code.                                                                                   |
| `Oneclick.Secret`        | `ONECLICK_SECRET`                           | `IntegrationSecret`                                                  | The Oneclick Mall API secret.                                                                                      |
| `Emulator.Enabled`       | `TRANSBANK_EMULATOR`                        | `false`                                                              | Turns the [emulator](#emulator) on.                                                                                |
| `Emulator.Path`          | code only                                   | `"transbank/emulator"`                                               | The URL path of the emulator page. Cannot be empty once trimmed of `/`.                                            |
| `Protect.Enabled`        | code only                                   | `false`                                                              | Makes [`Protect`](#protect) consume a token saved when the transaction was created.                                |
| `Protect.Store`          | `TRANSBANK_PROTECT_CACHE`                   | `""` (the default cache)                                             | The cache store that holds the tokens.                                                                             |
| `Protect.Prefix`         | code only                                   | `"transbank\|token"`                                                 | Starts the cache key of each token. Cannot be empty.                                                               |
| `FailureRedirects`       | code only                                   | none                                                                 | The [failure redirect](#failure-redirect) routes. Each needs a `Path` that starts with `/` (unique), a `Destination`, and a `Status` of `0` or `300`-`399`. |

The defaults come from `defaults()` in `settings.go`, and the environment is read in `Register` in `package.go`. `IntegrationSecret` and the integration keys are the public sandbox credentials Transbank publishes, not secrets.

Transbank gives you production credentials for each service you have contracted. Set them in your `.env` file:

```dotenv
TRANSBANK_ENV=production
WEBPAY_KEY=your-commerce-code
WEBPAY_SECRET=your-api-secret
```

> [!NOTE]
>
> Production keys do not work in the integration environment, and vice versa.

Read the resolved settings from any context that carries the application with `transbank.From(ctx)`, which returns a copy and panics when the package is not installed:

```go
cfg := transbank.From(ctx)

fmt.Println(cfg.Environment, cfg.Attempts)
```

## Logging

The package writes debug records with `slog.DebugContext`, so they follow your application's log level. The messages are `Creating transaction.`, `Committing transaction.`, `Retrieving transaction status.`, `Refunding transaction.`, `Capturing transaction.`, `Creating registration.`, `Finishing registration.`, `Deleting registration.` and `Response received.`.

The records carry `api_request` (the body sent), `raw_response` (the decoded answer) and `token`. The Oneclick `tbk_user` is masked everywhere, in the request and in the response, as its first 8 characters plus `...`. The package never logs the integration secret or a configured secret.

## Differences from the PHP package

This port follows Laravel Go idioms where they diverge from PHP Laravel. Every Go function takes a `context.Context` that carries the application, instead of a facade.

Dropped: Livewire traits, Filament, Boost skills, Facades (the services are package-level functions with a prefix, like `WebpayCreate` and `OneclickCommit`), `lang/es` translations (the emulator pages are English only), view and config publishing (configure with `transbank.New()` and the environment), Guzzle options, and float amounts (amounts are `int64` and the currency is CLP only).

Fixed bugs (each has a Go test that fails without the fix; the PHP fixes are in one upstream pull request, PR pending):

- B1: the `Detail` installments key is `installments_number`, and it is omitted from the body when `0`. PR pending.
- B2: `WebpayRefund` dispatches `TransactionCompleted`, not `TransactionCreating`. PR pending.
- B3: the `Content-Type` media type is parsed, so `application/json; charset=utf-8` is accepted. PR pending.
- B4: path parameters are escaped, so a token like `a/b c` is sent as `a%2Fb%20c`. PR pending.
- B5: `ReturnRequest` and `Protect` read the token with the same precedence, and `Token()` returns `(string, bool)` instead of a possible null. PR pending.
- B6: `IsAllSuccessful()` treats a detail without a `ResponseCode` as unsuccessful. PR pending.
- B7: the PHP README imported the wrong class for the redirect route. This README never mentions it. PR pending.
- B10: retried endpoints map `4xx` and `5xx` to an `*Error` instead of leaking the raw exception. PR pending.
- B11: `tbk_user` is masked in the logged response too. PR pending.
- B12: `OneclickDelete` accepts a `2xx` answer with an empty body. PR pending.
- B13 and B14: the failure redirect rebuilds its query from scratch, so a destination that already has a query keeps it, and the value `0` is kept. PR pending.

Other changes:

* **Services, not a global snapshot.** `Register` stores the resolved `Config` as the application's services, and every call reads it from the context. Two applications in one process never share settings.
* **`Config.Attempts`** replaces `http.retries`. Laravel's `retry(3)` means three attempts in total, and "retries" would suggest four.
* **`TRANSBANK_ENV` is strict.** PHP treats any other text as integration; a typo should fail at startup, not call the sandbox silently.
* **`authorization_code` is a `string`.** PHP types it `int`, which drops leading zeros such as `000000`.
* **Typed structs** replace PHP's dynamic `Fluent` access, `ArrayAccess` and immutability helpers, so those tests have no Go counterpart.
* **No process-wide validation flag.** PHP's static `WebpayRequest::$validate` is replaced by `ReturnRequest.Validate()`, and your handler decides what to do with the error.
* **`Protect` consumes a token atomically**, with a cache compare-and-swap instead of a read followed by a delete.
* **Two failure redirects cannot share a `Path`.** Startup fails instead of the router failing at boot.
* **The emulator** answers `501` for refunds, captures and every Oneclick endpoint, as the PHP code intends. PHP's regex quirk (Oneclick `POST transactions` answering as a Webpay create, and Oneclick `GET transactions/{buyOrder}` and `PUT transactions/capture` answering `404`) is not ported. The emulator page URL is built from the application URL.
* **The PHP exception code** (the syslog level) is dropped. Errors are typed values that match sentinels with `errors.Is`.
* Error messages follow Go style: prefixed with `transbank:`.

## Security

If you discover any security-related issues, please email darkghosthunter@gmail.com instead of using the issue tracker.

# License

This specific package version is licensed under the terms of the [MIT License](LICENSE.md), at the time of publishing.

[Laravel](https://laravel.com) is a Trademark of [Taylor Otwell](https://github.com/TaylorOtwell/). Copyright © 2011–2026 Laravel LLC.
