package correlation

import (
	"context"
	"testing"
)

func TestWithFrom(t *testing.T) {
	ctx := With(context.Background(), "req-1")
	if From(ctx) != "req-1" {
		t.Fatalf("got %q", From(ctx))
	}
	for _, blank := range []string{"", "   "} {
		if got := From(With(context.Background(), blank)); got != "" {
			t.Fatalf("blank id %q stored as %q", blank, got)
		}
	}
	if From(context.Background()) != "" {
		t.Fatal("plain context must have no id")
	}
	if From(With(ctx, "")) != "req-1" {
		t.Fatal("a blank id must not erase an existing one")
	}
}
