// Package correlation carries a request's correlation ID in a context so the API, audit events, outbox events and
// the worker can all record the same value (T1-AC-072, T1-AC-138). It has no dependencies on other packages.
package correlation

import (
	"context"
	"strings"
)

type key struct{}

// With returns a context carrying id. A blank id is ignored and the context is returned unchanged.
func With(ctx context.Context, id string) context.Context {
	if strings.TrimSpace(id) == "" {
		return ctx
	}
	return context.WithValue(ctx, key{}, id)
}

// From returns the correlation ID carried by ctx, or "".
func From(ctx context.Context) string {
	id, _ := ctx.Value(key{}).(string)
	return id
}
