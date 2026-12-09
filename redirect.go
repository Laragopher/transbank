package transbank

import (
	"net/http"
	"net/url"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/urls"
	"go.laravel.com/web"
)

// failureKeys are the inputs the failure route forwards, in output order.
var failureKeys = []string{"token_ws", "TBK_TOKEN", "TBK_ID_SESION", "TBK_ORDEN_COMPRA", "token", "url_webpay"}

// middlewareKeys are the inputs [RedirectFailure] forwards, in output order.
var middlewareKeys = []string{"token_ws", "TOKEN_WS", "token", "TBK_TOKEN", "TBK_ID_SESION", "TBK_ORDEN_COMPRA", "url_webpay"}

// redirectQuery returns the keys that have a non-empty value in the request,
// in the order given, URL-encoded and joined with "&". A value such as "0" is
// kept.
func redirectQuery(r *web.Request, keys []string) string {
	var parts []string
	for _, key := range keys {
		if value := r.FormValue(key); value != "" {
			parts = append(parts, url.QueryEscape(key)+"="+url.QueryEscape(value))
		}
	}

	return strings.Join(parts, "&")
}

// withQuery appends the query to the location, after "?" or after "&" when the
// location already has a query, so the existing query is kept. An empty query
// leaves the location as it is.
func withQuery(location, query string) string {
	if query == "" {
		return location
	}
	separator := "?"
	if strings.Contains(location, "?") {
		separator = "&"
	}

	return location + separator + query
}

// registerRedirects installs a Bare route (no session, no CSRF) for each
// configured failure redirect. Transbank posts the failed payment there, and
// the customer is redirected to the destination with the Transbank inputs in
// the query.
func registerRedirects(app *laravel.Registrar, cfg Config) {
	for _, entry := range cfg.FailureRedirects {
		app.Bare(func(route *routing.Router, _ *config.Config) {
			route.Post(entry.Path, failureHandler(entry))
		})
	}
}

// failureHandler answers 404 when the request has none of the failure inputs.
// Otherwise it redirects to the destination of the entry, with the inputs in
// the query, using the status of the entry or 303 when it has none.
func failureHandler(entry FailureRedirect) func(*web.Request) *web.Response {
	status := entry.Status
	if status == 0 {
		status = http.StatusSeeOther
	}

	return func(r *web.Request) *web.Response {
		query := redirectQuery(r, failureKeys)
		if query == "" {
			return web.Abort(http.StatusNotFound)
		}

		return web.Redirect(withQuery(entry.Destination, query)).WithStatus(status)
	}
}

// RedirectFailure is a [web.Middleware] that turns the POST Transbank sends
// into a GET: it redirects with 303 to the named route, or to the current URL
// when Route is empty, with the Transbank inputs in the query. Other methods
// pass through.
type RedirectFailure struct {
	// Route is the name of the route to redirect to.
	Route string
}

// Handle redirects a POST request and runs next for any other method. An
// unknown route name is a 500.
func (m RedirectFailure) Handle(r *web.Request, next web.Next) *web.Response {
	if r.Method != http.MethodPost {
		return next(r)
	}
	target := r.URL.String()
	if m.Route != "" {
		var err error
		if target, err = urls.Route(r, m.Route); err != nil {
			return web.Fail(err)
		}
	}

	return web.Redirect(withQuery(target, redirectQuery(r, middlewareKeys))).WithStatus(http.StatusSeeOther)
}
