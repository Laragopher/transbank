package transbank

import (
	"net/url"

	"go.laravel.com/web"
)

// Response is the answer to the creation of a transaction or a registration:
// the token and the Transbank URL the browser must be sent to.
type Response struct {
	// Token is the transaction or registration token.
	Token string
	// URL is the Transbank page that receives the token.
	URL string
	// TokenName is the key of the token: [WebpayTokenName] or [OneclickTokenName].
	TokenName string
}

// String returns the URL with the token as a query parameter.
func (r Response) String() string {
	return r.URL + "?" + url.Values{r.TokenName: {r.Token}}.Encode()
}

// Redirect returns an HTTP redirect to [Response.String].
func (r Response) Redirect() *web.Response {
	return web.Redirect(r.String())
}
