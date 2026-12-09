package transbank

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
)

// The debug messages of the package.
const (
	logCreatingTransaction   = "Creating transaction."
	logCommittingTransaction = "Committing transaction."
	logRetrievingStatus      = "Retrieving transaction status."
	logRefundingTransaction  = "Refunding transaction."
	logCapturingTransaction  = "Capturing transaction."
	logCreatingRegistration  = "Creating registration."
	logFinishingRegistration = "Finishing registration."
	logDeletingRegistration  = "Deleting registration."
	logResponseReceived      = "Response received."
)

// logRequest writes a debug record with the request attributes, tbk_user
// masked, followed by attrs.
func logRequest(ctx context.Context, message string, request APIRequest, attrs ...any) {
	slog.DebugContext(ctx, message, append([]any{"api_request", maskAttributes(request.Attributes)}, attrs...)...)
}

// logResponse writes the "Response received." debug record with the request
// attributes and the decoded response, both with tbk_user masked, and the
// token when it is not empty.
func logResponse(ctx context.Context, request APIRequest, response map[string]any, token string) {
	attrs := []any{"api_request", maskAttributes(request.Attributes), "raw_response", maskAttributes(response)}
	if token != "" {
		attrs = append(attrs, "token", token)
	}
	slog.DebugContext(ctx, logResponseReceived, attrs...)
}

// maskAttributes returns a copy of attributes whose tbk_user is masked, so the
// original map, which goes to Transbank, never changes.
func maskAttributes(attributes map[string]any) map[string]any {
	masked := maps.Clone(attributes)
	if value, ok := masked["tbk_user"]; ok {
		masked["tbk_user"] = maskTbkUser(fmt.Sprint(value))
	}

	return masked
}

// maskTbkUser keeps the first 8 characters of a tbk_user and replaces the rest
// with "...".
func maskTbkUser(tbkUser string) string {
	if len(tbkUser) > 8 {
		tbkUser = tbkUser[:8]
	}

	return tbkUser + "..."
}
