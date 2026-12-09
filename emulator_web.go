package transbank

import (
	"embed"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/web"
)

//go:embed views
var viewFiles embed.FS

// returnParam is one input of the return to the commerce, in the order the
// commerce receives it.
type returnParam struct {
	Name, Value string
}

// choice returns the form value when it is one of the allowed values, and the
// fallback otherwise.
func choice(r *web.Request, key, fallback string, allowed ...string) string {
	if value := r.FormValue(key); slices.Contains(allowed, value) {
		return value
	}

	return fallback
}

// formatAmount writes the amount with "." as the thousands separator, like
// number_format($amount, 0, ',', '.').
func formatAmount(amount int64) string {
	digits := strconv.FormatInt(amount, 10)
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign, digits = "-", digits[1:]
	}
	// Insert a dot before every group of three digits, counting from the right.
	var out []byte
	for i := range len(digits) {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, digits[i])
	}

	return sign + string(out)
}

// showEmulator renders the emulator page of the transaction named by the
// token_ws input. An unknown token is a 404.
func showEmulator(r *web.Request) *web.Response {
	token := r.FormValue("token_ws")
	entry, found, err := loadEntry(r, token)
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}

	return web.View("transbank::webpay", map[string]any{
		"Token":    token,
		"Amount":   formatAmount(entry.Amount),
		"BuyOrder": entry.BuyOrder,
	})
}

// submitEmulator stores the options the developer chose and sends the
// customer back to the commerce, with a 303 or with an auto-submitted form.
// Values outside the allowed ones fall back to their defaults.
func submitEmulator(r *web.Request) *web.Response {
	token := r.FormValue("token_ws")
	entry, found, err := loadEntry(r, token)
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}

	entry.Result = choice(r, "result", "approve", "approve", "reject", "abort", "fail")
	entry.ReturnMethod = choice(r, "method", "auto", "auto", "get", "post")
	entry.TokenKey = choice(r, "token_key", "auto", "auto", "token_ws", "TOKEN_WS", "token")
	entry.TBK = choice(r, "tbk", "auto", "auto", "all", "none")
	if err := saveEntry(r, token, entry); err != nil {
		return web.Fail(err)
	}

	params := returnParams(entry, token)
	if entry.ReturnMethod == "post" {
		return web.View("transbank::post-return", map[string]any{"URL": entry.ReturnURL, "Params": params})
	}

	return web.Redirect(withQuery(entry.ReturnURL, encodeParams(params))).WithStatus(http.StatusSeeOther)
}

// encodeParams joins the params as a URL-encoded query, keeping their order.
func encodeParams(params []returnParam) string {
	pairs := make([]string, len(params))
	for i, param := range params {
		pairs[i] = url.QueryEscape(param.Name) + "=" + url.QueryEscape(param.Value)
	}

	return strings.Join(pairs, "&")
}

// returnParams builds the inputs of the return in insertion order. The token
// key is TBK_TOKEN only for an abort with the automatic key, else token_ws.
// The TBK trio is added for an abort or a fail with tbk auto, always with tbk
// all, and never with tbk none; an existing TBK_TOKEN keeps its first place.
func returnParams(entry emulatorEntry, token string) []returnParam {
	aborted := entry.Result == "abort" || entry.Result == "fail"
	key := entry.TokenKey
	if key == "auto" {
		key = "token_ws"
		if entry.Result == "abort" {
			key = "TBK_TOKEN"
		}
	}
	params := []returnParam{{key, token}}
	if entry.TBK == "all" || (entry.TBK == "auto" && aborted) {
		if key != "TBK_TOKEN" {
			params = append(params, returnParam{"TBK_TOKEN", token})
		}
		params = append(params, returnParam{"TBK_ORDEN_COMPRA", entry.BuyOrder}, returnParam{"TBK_ID_SESION", entry.SessionID})
	}

	return params
}
