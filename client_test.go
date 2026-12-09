package transbank_test

import (
	"errors"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclient"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"github.com/laragopher/transbank"
)

const (
	integrationURL = "https://webpay3gint.transbank.cl/"
	endpoint       = "rswebpaytransaction/api/webpay/v1.3/transactions"
)

var webpayRequest = transbank.APIRequest{
	Service:    transbank.ServiceWebpay,
	Action:     "create",
	Attributes: map[string]any{"foo": "bar"},
}

// fakeTransbank installs the HTTP fake that stands in for both Transbank
// hosts and rejects any request it was not told about.
func fakeTransbank(client *laraveltest.Client, answer httpclienttest.Answer) *httpclienttest.Fake {
	return httpclienttest.New(client).PreventStrayRequests().Respond("transbank.cl/*", answer)
}

func jsonOK() httpclienttest.Response { return httpclienttest.JSON(map[string]any{"baz": "quz"}) }

func sendPost(client *laraveltest.Client, path string) error {
	_, err := transbank.Send(client.Context(), webpayRequest, "post", path, false)

	return err
}

func TestSendBuildsTheConfiguredRequest(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, jsonOK())

	res, err := transbank.Send(client.Context(), webpayRequest, "post", endpoint, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Text(); got != `{"baz":"quz"}` {
		t.Fatalf("body = %s", got)
	}
	fake.AssertSent(func(r *httpclienttest.Request) bool {
		body := r.Data()

		return r.Method == "POST" && r.URL == integrationURL+endpoint &&
			r.HasHeader("Tbk-Api-Key-Id", transbank.WebpayIntegrationKey) &&
			r.HasHeader("Tbk-Api-Key-Secret", transbank.IntegrationSecret) &&
			r.HasHeader("Accept", "application/json") &&
			r.HasHeader("User-Agent", "go:laragopher/transbank/"+transbank.Version) &&
			len(body) == 1 && body["foo"] == "bar"
	})
}

func TestSendUsesCustomAttempts(t *testing.T) {
	client := newApp(t, func(c *transbank.Config) { c.Attempts = 5 })
	fake := fakeTransbank(client, httpclienttest.Status(503).WithHeader("Content-Type", "application/json").WithBody([]byte(`{}`)))

	if err := sendPost(client, endpoint); !errors.Is(err, transbank.ErrServer) {
		t.Fatalf("err = %v", err)
	}
	fake.AssertSentCount(5)
}

// blockingTransport never answers: it waits for the request context to end.
type blockingTransport struct{}

func (blockingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case <-time.After(2 * time.Second):
		return nil, errors.New("the timeout was not applied")
	}
}

func TestSendUsesCustomTimeout(t *testing.T) {
	vars := maps.Clone(noEnv)
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{transbank.New(func(c *transbank.Config) { c.Timeout = 50 * time.Millisecond; c.Attempts = 1 })},
		HTTP:     func(c *httpclient.Client) *httpclient.Client { return c.Transport(blockingTransport{}) },
	}, laraveltest.Env(vars))

	err := sendPost(client, endpoint)
	var connection *httpclient.ConnectionError
	if !errors.Is(err, transbank.ErrNetwork) || !errors.As(err, &connection) || !connection.Timeout() {
		t.Fatalf("err = %v, want a timeout", err)
	}
}

func TestSendSetsTheHeadersOfEachService(t *testing.T) {
	client := newApp(t, func(c *transbank.Config) {
		c.Webpay = transbank.Credentials{Key: "web-key", Secret: "web-secret"}
		c.Oneclick = transbank.Credentials{Key: "one-key", Secret: "one-secret"}
	})
	fake := fakeTransbank(client, jsonOK())

	for service, want := range map[transbank.Service][2]string{
		transbank.ServiceWebpay:   {"web-key", "web-secret"},
		transbank.ServiceOneclick: {"one-key", "one-secret"},
	} {
		if _, err := transbank.Send(client.Context(), transbank.APIRequest{Service: service}, "post", endpoint, false); err != nil {
			t.Fatal(err)
		}
		fake.AssertSent(func(r *httpclienttest.Request) bool {
			return r.HasHeader("Tbk-Api-Key-Id", want[0]) && r.HasHeader("Tbk-Api-Key-Secret", want[1])
		})
	}
}

func TestSendUsesTheIntegrationURLWhenNotProduction(t *testing.T) {
	client := newApp(t, func(c *transbank.Config) { c.Environment = transbank.EnvironmentIntegration })
	fake := fakeTransbank(client, jsonOK())

	if err := sendPost(client, endpoint); err != nil {
		t.Fatal(err)
	}
	fake.AssertSent(func(r *httpclienttest.Request) bool {
		return strings.HasPrefix(r.URL, "https://webpay3gint.transbank.cl/")
	})
}

func TestSendUsesTheProductionURLOnProduction(t *testing.T) {
	client := newApp(t, func(c *transbank.Config) { c.Environment = transbank.EnvironmentProduction })
	fake := fakeTransbank(client, jsonOK())

	if err := sendPost(client, endpoint); err != nil {
		t.Fatal(err)
	}
	fake.AssertSent(func(r *httpclienttest.Request) bool {
		return strings.HasPrefix(r.URL, "https://webpay3g.transbank.cl/")
	})
}

func TestConnectionErrorIsErrNetwork(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, httpclienttest.FailedConnection())

	err := sendPost(client, endpoint)
	var connection *httpclient.ConnectionError
	if !errors.Is(err, transbank.ErrNetwork) || !errors.Is(err, transbank.ErrTransbank) || !errors.As(err, &connection) {
		t.Fatalf("err = %v", err)
	}
	var tbkErr *transbank.Error
	if !errors.As(err, &tbkErr) || tbkErr.Message != "could not establish a connection with Transbank" || tbkErr.Request.Action != "create" {
		t.Fatalf("error = %+v", tbkErr)
	}
}

func TestUnprocessableEntityIsReturnedAsAResponse(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, httpclienttest.JSON(map[string]any{"error_message": "bad"}).WithStatus(422))

	res, err := transbank.Send(client.Context(), webpayRequest, "post", endpoint, false)
	if err != nil || res.Status != 422 {
		t.Fatalf("res = %v, err = %v", res, err)
	}
	fake.AssertSentCount(1)
}

func TestAnyOtherErrorIsErrUnknown(t *testing.T) {
	client := newApp(t)
	httpclienttest.New(client).PreventStrayRequests() // no answer registered: the fake fails with ErrNotFaked

	err := sendPost(client, endpoint)
	var tbkErr *transbank.Error
	if !errors.Is(err, transbank.ErrUnknown) || !errors.As(err, &tbkErr) || tbkErr.Message != "an error occurred when communicating with Transbank" || tbkErr.Err == nil {
		t.Fatalf("err = %v", err)
	}
}

func TestSuccessfulResponseIsReturned(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, jsonOK())

	res, err := transbank.Send(client.Context(), webpayRequest, "post", endpoint, false)
	if err != nil || res.Status != 200 {
		t.Fatalf("res = %v, err = %v", res, err)
	}
}

func TestNonJSONResponseIsErrServer(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, httpclienttest.Text(`{"baz":"quz"}`).WithHeader("Content-Type", "text/html"))

	err := sendPost(client, endpoint)
	var tbkErr *transbank.Error
	if !errors.Is(err, transbank.ErrServer) || !errors.As(err, &tbkErr) || tbkErr.Message != "the response was not JSON" || tbkErr.Response == nil {
		t.Fatalf("err = %v", err)
	}
}

func TestEmptyResponseIsErrServer(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, httpclienttest.Status(200))

	if err := sendPost(client, endpoint); !errors.Is(err, transbank.ErrServer) {
		t.Fatalf("err = %v", err)
	}
}

func TestRedirectionIsErrServer(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, jsonOK().WithStatus(301).WithHeader("Location", "https://example.com/"))

	err := sendPost(client, endpoint)
	var tbkErr *transbank.Error
	if !errors.Is(err, transbank.ErrServer) || !errors.As(err, &tbkErr) || tbkErr.Message != "the response was a redirection" {
		t.Fatalf("err = %v", err)
	}
}

func TestServerErrorIsErrServerWithTheErrorMessage(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, httpclienttest.JSON(map[string]any{"error_message": "test_error"}).WithStatus(500))

	err := sendPost(client, endpoint+"/refunds") // never retried
	var tbkErr *transbank.Error
	if !errors.Is(err, transbank.ErrServer) || !errors.As(err, &tbkErr) || tbkErr.Message != "test_error" || tbkErr.Response.Status != 500 {
		t.Fatalf("err = %v", err)
	}
}

func TestClientErrorIsErrClientWithTheErrorMessage(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, httpclienttest.JSON(map[string]any{"error_message": "test_error"}).WithStatus(400))

	err := sendPost(client, endpoint+"/refunds") // never retried
	var tbkErr *transbank.Error
	if !errors.Is(err, transbank.ErrClient) || errors.Is(err, transbank.ErrServer) || !errors.As(err, &tbkErr) || tbkErr.Message != "test_error" {
		t.Fatalf("err = %v", err)
	}
}

func TestErrorWithoutAnErrorMessageUsesTheRawBody(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, httpclienttest.JSON(map[string]any{"other": 1}).WithStatus(400))

	var tbkErr *transbank.Error
	if err := sendPost(client, endpoint); !errors.As(err, &tbkErr) || tbkErr.Message != `{"other":1}` {
		t.Fatalf("err = %v", err)
	}
}

func TestReadMethodSendsNoBody(t *testing.T) {
	client := newApp(t)
	fake := fakeTransbank(client, jsonOK())

	if _, err := transbank.Send(client.Context(), webpayRequest, "get", endpoint+"/abc", false); err != nil {
		t.Fatal(err)
	}
	fake.AssertSent(func(r *httpclienttest.Request) bool { return r.Method == "GET" && len(r.Body) == 0 })
}

func TestOnlyConnectionErrorsAndServerErrorsAreRetried(t *testing.T) {
	cases := []struct {
		name     string
		answer   httpclienttest.Answer
		attempts int
	}{
		{"connection error", httpclienttest.FailedConnection(), 3},
		{"500", httpclienttest.JSON(map[string]any{}).WithStatus(500), 3},
		{"422", httpclienttest.JSON(map[string]any{}).WithStatus(422), 1},
		{"400", httpclienttest.JSON(map[string]any{}).WithStatus(400), 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client := newApp(t)
			fake := fakeTransbank(client, c.answer)

			_ = sendPost(client, endpoint)
			fake.AssertSentCount(c.attempts)
		})
	}
}

func TestRefundAndCaptureAreNeverRetried(t *testing.T) {
	for _, path := range []string{endpoint + "/abc/refunds", endpoint + "/abc/capture"} {
		t.Run(path, func(t *testing.T) {
			client := newApp(t)
			fake := fakeTransbank(client, httpclienttest.FailedConnection())

			if err := sendPost(client, path); !errors.Is(err, transbank.ErrNetwork) {
				t.Fatalf("err = %v", err)
			}
			fake.AssertSentCount(1)
		})
	}
}

// B3: PHP compares the Content-Type exactly and rejects a charset parameter.
func TestContentTypeWithCharsetIsAccepted(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, jsonOK().WithHeader("Content-Type", "application/json; charset=utf-8"))

	if err := sendPost(client, endpoint); err != nil {
		t.Fatalf("err = %v", err)
	}
}

// B10: PHP rethrows a raw exception for 4xx and 5xx on retried endpoints.
func TestRetriedEndpointsMapClientAndServerErrors(t *testing.T) {
	client := newApp(t) // Attempts 3
	fake := fakeTransbank(client, httpclienttest.NewSequence(
		httpclienttest.JSON(map[string]any{"error_message": "nope"}).WithStatus(400),
		httpclienttest.JSON(map[string]any{}).WithStatus(503),
		httpclienttest.JSON(map[string]any{}).WithStatus(503),
		httpclienttest.JSON(map[string]any{}).WithStatus(503),
	))

	if err := sendPost(client, endpoint); !errors.Is(err, transbank.ErrClient) {
		t.Fatalf("400: err = %v", err)
	}
	if err := sendPost(client, endpoint); !errors.Is(err, transbank.ErrServer) {
		t.Fatalf("503: err = %v", err)
	}
	fake.AssertSentCount(4) // 1 for the 400, 3 for the 503 sequence
}

// B12: Oneclick delete answers 2xx with an empty body.
func TestEmptyBodyIsAcceptedOnlyWhenAllowed(t *testing.T) {
	client := newApp(t)
	fakeTransbank(client, httpclienttest.Status(204))

	if _, err := transbank.Send(client.Context(), webpayRequest, "delete", endpoint, true); err != nil {
		t.Fatalf("emptyBody true: err = %v", err)
	}
	if _, err := transbank.Send(client.Context(), webpayRequest, "delete", endpoint, false); !errors.Is(err, transbank.ErrServer) {
		t.Fatalf("emptyBody false: err = %v", err)
	}
}

func TestMaskTbkUserKeepsTheFirstEightCharacters(t *testing.T) {
	for in, want := range map[string]string{"e7b4a2c1-9f3d-4e6a": "e7b4a2c1...", "abc": "abc..."} {
		if got := transbank.MaskTbkUser(in); got != want {
			t.Errorf("MaskTbkUser(%q) = %q, want %q", in, got, want)
		}
	}
}
