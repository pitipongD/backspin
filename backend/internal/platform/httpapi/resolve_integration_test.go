package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/testdb"
)

func resolveIn(t *testing.T, w *staffWorld, org string, r Resolver, id string) (string, string, bool) {
	t.Helper()
	var o, v string
	var found bool
	err := w.h.env.App.WithTenantTx(context.Background(), w.h.tenant(org), func(tx pgx.Tx) (err error) {
		o, v, found, err = r(context.Background(), tx, id)
		return
	})
	if err != nil {
		t.Fatal(err)
	}
	return o, v, found
}

func TestResolve_ReturnsOrgAndVenueForVisibleResources(t *testing.T) {
	w := newStaffWorld(t)
	for name, c := range map[string]struct {
		r         Resolver
		id, venue string
	}{
		"court": {CourtResolver(), w.cA1, w.vA1}, "venue": {VenueResolver(), w.vA1, w.vA1},
		"booking": {BookingResolver(), w.bA1, w.vA1}, "payment": {PaymentResolver(), w.pA1, w.vA1},
		"court2": {CourtResolver(), w.cA2, w.vA2}, "payment2": {PaymentResolver(), w.pA2, w.vA2},
	} {
		o, v, found := resolveIn(t, w, testdb.OrgA, c.r, c.id)
		if !found || o != testdb.OrgA || v != c.venue {
			t.Fatalf("%s: %q %q %v", name, o, v, found)
		}
	}
}

func TestResolve_OtherOrganizationUnknownAndMalformedAreNotFound(t *testing.T) {
	w := newStaffWorld(t)
	for name, c := range map[string]struct {
		r  Resolver
		id string
	}{
		"court B": {CourtResolver(), w.cB}, "venue B": {VenueResolver(), w.vB},
		"booking B": {BookingResolver(), w.bB}, "payment B": {PaymentResolver(), w.pB},
		"unknown":   {BookingResolver(), "00000000-0000-4000-8000-000000000001"},
		"malformed": {PaymentResolver(), "not-a-uuid"},
	} {
		if _, _, found := resolveIn(t, w, testdb.OrgA, c.r, c.id); found {
			t.Fatalf("%s resolved from organization A's context", name)
		}
	}
}

func (w *staffWorld) guardedKinds() map[string]string {
	h := w.h
	routes := map[string]struct {
		r Resolver
	}{"court": {CourtResolver()}, "venue": {VenueResolver()}, "booking": {BookingResolver()}, "payment": {PaymentResolver()}}
	for kind, c := range routes {
		h.app.Get("/api/v1/test/"+kind+"/:id", Authenticator(h.opts), RequireFunctionFor(h.opts, "bookings.view", "id", c.r),
			func(c fiber.Ctx) error { return c.SendString("ok") })
	}
	return map[string]string{"court": w.cA1, "venue": w.vA1, "booking": w.bA1, "payment": w.pA1}
}

func (w *staffWorld) denials(t *testing.T) int { return w.h.denials(t) }

// Review focus 1.
func TestRequireFunctionFor_InvisibleResourceIs404WithAnEvent(t *testing.T) {
	w := newStaffWorld(t)
	mine := w.guardedKinds()
	other := map[string]string{"court": w.cB, "venue": w.vB, "booking": w.bB, "payment": w.pB}
	var first string
	n := w.denials(t)
	check := func(label, kind, id string) {
		resp, body := do(t, w.h.app, http.MethodGet, "/api/v1/test/"+kind+"/"+id, bearer(w.owner))
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: got %d %s", label, resp.StatusCode, body)
		}
		if got := stable(t, body); first == "" {
			first = got
		} else if got != first {
			t.Fatalf("%s: the 404 body differs", label)
		}
		n++
		if got := w.denials(t); got != n {
			t.Fatalf("%s: %d denial events, want %d", label, got, n)
		}
	}
	for kind := range mine {
		check(kind+" of B", kind, other[kind])
		check(kind+" unknown", kind, "00000000-0000-4000-8000-000000000009")
		check(kind+" malformed", kind, "not-a-uuid")
	}
}

func TestRequireFunctionFor_MissingFunctionIs403WithAnEvent(t *testing.T) {
	w := newStaffWorld(t)
	mine := w.guardedKinds()
	n := w.denials(t)
	for kind, id := range mine {
		resp, body := do(t, w.h.app, http.MethodGet, "/api/v1/test/"+kind+"/"+id, bearer(w.noGrant))
		if kind != "" && resp.StatusCode != http.StatusNotFound { // a user with no organization sees nothing: 404
			t.Fatalf("%s: got %d %s", kind, resp.StatusCode, body)
		}
		n++
	}
	if got := w.denials(t); got != n {
		t.Fatalf("%d events, want %d", got, n)
	}
	// a member without the function sees the resource and gets 403
	w.h.app.Get("/api/v1/test/finance/:id", Authenticator(w.h.opts), RequireFunctionFor(w.h.opts, "reports.view", "id", BookingResolver()),
		func(c fiber.Ctx) error { return c.SendString("ok") })
	before := w.denials(t)
	if resp, _ := do(t, w.h.app, http.MethodGet, "/api/v1/test/finance/"+w.bA1, bearer(w.deskStaff)); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("desk staff without reports.view got %d", resp.StatusCode)
	}
	if got := w.denials(t); got != before+1 {
		t.Fatalf("%d events, want %d", got, before+1)
	}
}

func TestRequireFunctionFor_AllowedWritesNoEvent(t *testing.T) {
	w := newStaffWorld(t)
	mine := w.guardedKinds()
	for kind, id := range mine {
		for name, tok := range map[string]string{"owner": w.owner, "manager": w.mgr1, "desk": w.deskStaff} {
			if resp, body := do(t, w.h.app, http.MethodGet, "/api/v1/test/"+kind+"/"+id, bearer(tok)); resp.StatusCode != http.StatusOK {
				t.Fatalf("%s %s: %d %s", kind, name, resp.StatusCode, body)
			}
		}
	}
	if got := w.denials(t); got != 0 {
		t.Fatalf("allowed requests wrote %d events", got)
	}
}
