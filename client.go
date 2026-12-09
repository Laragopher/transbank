package transbank

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strings"

	"go.laravel.com/httpclient"
)

const (
	headerKey          = "Tbk-Api-Key-Id"
	headerSecret       = "Tbk-Api-Key-Secret"
	productionBaseURL  = "https://webpay3g.transbank.cl/"
	integrationBaseURL = "https://webpay3gint.transbank.cl/"
	userAgent          = "go:laragopher/transbank/" + Version
)

// send calls Transbank and maps every outcome to a response or an [*Error].
// It sends the service credentials of the request, applies the configured
// timeout, and retries connection errors and 5xx answers up to Config.Attempts
// times, except for refunds and captures, which are never retried. The body is
// the request attributes, and a GET sends none. A 2xx answer with an empty
// body is accepted only when emptyBody is true. The params are name and value
// pairs for the {name} placeholders of the endpoint; the client escapes the
// values, so a token with a slash or a space stays one path segment.
//
// The ctx must carry the application. The returned error is an [*Error].
func send(ctx context.Context, request APIRequest, method, endpoint string, emptyBody bool, params ...string) (*httpclient.Response, error) {
	cfg := From(ctx)
	client := newClient(ctx, cfg, request, params)

	method = strings.ToUpper(method)
	if method != http.MethodGet {
		body := request.Attributes
		if body == nil {
			body = map[string]any{}
		}
		client = client.JSON(body)
	}
	if isRetried(endpoint) {
		client = client.Retry(cfg.Attempts).RetryWhen(retryable)
	}

	res, err := client.Send(ctx, method, endpoint)

	return outcome(request, res, err, emptyBody)
}

// newClient builds the HTTP client of a request: the base URL of the
// configured environment, the credentials of the request service, the
// timeout, the emulator transport when it is enabled, and the escaped path
// parameters. A redirect is returned as it is, not followed.
func newClient(ctx context.Context, cfg Config, request APIRequest, params []string) *httpclient.Client {
	credentials, base := cfg.Webpay, integrationBaseURL
	if request.Service == ServiceOneclick {
		credentials = cfg.Oneclick
	}
	if cfg.Environment == EnvironmentProduction {
		base = productionBaseURL
	}

	client := httpclient.BaseURL(base).
		AcceptJSON().
		Header(headerKey, credentials.Key).
		Header(headerSecret, credentials.Secret).
		UserAgent(userAgent).
		Timeout(cfg.Timeout).
		CheckRedirect(func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse })

	if cfg.Emulator.Enabled {
		client = client.Transport(newEmulatorTransport(ctx, cfg))
	}

	if len(params) > 0 {
		pairs := make([]any, len(params))
		for i, param := range params {
			pairs[i] = param
		}
		client = client.URLParameters(pairs...)
	}

	return client
}

// isRetried reports whether a failed call to the endpoint may be repeated.
// Refunds and captures never are, because a repeat could move money twice.
func isRetried(endpoint string) bool {
	return !strings.Contains(endpoint, "/refunds") && !strings.Contains(endpoint, "/capture")
}

// retryable reports whether a failed attempt is worth repeating: a connection
// error or a 5xx answer.
func retryable(err error, _ int) bool {
	var status *httpclient.StatusError
	if errors.As(err, &status) {
		return status.Response.Status >= http.StatusInternalServerError
	}

	var connection *httpclient.ConnectionError

	return errors.As(err, &connection)
}

// outcome maps the result of an HTTP call to the response or the [*Error]. A [*httpclient.StatusError], which a retried call returns instead of the
// response, is unwrapped to its response first. A 422 is a normal response.
func outcome(request APIRequest, res *httpclient.Response, err error, emptyBody bool) (*httpclient.Response, error) {
	var status *httpclient.StatusError
	var connection *httpclient.ConnectionError
	switch {
	case errors.As(err, &status):
		res = status.Response
	case errors.As(err, &connection):
		return nil, newError(ErrNetwork, messageNetwork, request, nil, err)
	case err != nil:
		return nil, newError(ErrUnknown, messageUnknown, request, nil, err)
	}

	if len(res.Body) == 0 && emptyBody && res.Successful() {
		return res, nil
	}
	if len(res.Body) == 0 || !isJSON(res) {
		return nil, newError(ErrServer, messageNotJSON, request, res, nil)
	}

	switch {
	case res.Redirect():
		return nil, newError(ErrServer, messageRedirect, request, res, nil)
	case res.ClientError() && res.Status != http.StatusUnprocessableEntity:
		return nil, newError(ErrClient, errorMessage(res), request, res, nil)
	case res.ServerError():
		return nil, newError(ErrServer, errorMessage(res), request, res, nil)
	}

	return res, nil
}

// isJSON reports whether the Content-Type media type of the response is
// application/json, so a charset parameter is accepted.
func isJSON(res *httpclient.Response) bool {
	mediaType, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))

	return err == nil && mediaType == "application/json"
}

// errorMessage returns the error_message of a JSON error body, or the raw
// body when the key is missing.
func errorMessage(res *httpclient.Response) string {
	var body struct {
		ErrorMessage string `json:"error_message"`
	}
	if json.Unmarshal(res.Body, &body) == nil && body.ErrorMessage != "" {
		return body.ErrorMessage
	}

	return string(res.Body)
}
