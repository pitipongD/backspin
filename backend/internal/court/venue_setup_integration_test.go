package court

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
)

// Slice 30: the venue lifecycle behind the venue routes.

const venueActor = "c0000000-0000-4000-8000-000000009301"

var venueStatuses = []string{"draft", "pending_review", "approved", "published", "rejected", "suspended", "unpublished", "archived"}

func venueGoodPolicy() VenuePolicy {
	return VenuePolicy{SlotMinutes: 60, BookingHorizonDays: 14, HoldTTLSeconds: 900, BufferMinutes: 0}
}

func venueTx(t *testing.T, env *testdb.Env, fn func(ctx context.Context, tx pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	return env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error { return fn(ctx, tx) })
}

func venueDraft(t *testing.T, env *testdb.Env, name string) VenueView {
	t.Helper()
	var v VenueView
	err := venueTx(t, env, func(ctx context.Context, tx pgx.Tx) (err error) {
		v, err = CreateVenueDraft(ctx, tx, venueActor, NewVenueDraft{OrganizationID: testdb.OrgA, Name: name, Timezone: "Asia/Bangkok", Policy: venueGoodPolicy()})
		return
	})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func venueSetStatus(t *testing.T, env *testdb.Env, id, status string) {
	t.Helper()
	if _, err := env.Owner.Exec(context.Background(), `UPDATE venues SET status = $2 WHERE id = $1`, id, status); err != nil {
		t.Fatal(err)
	}
}

func venueAddCourt(t *testing.T, env *testdb.Env, venue, status string) {
	t.Helper()
	if _, err := env.Owner.Exec(context.Background(), `INSERT INTO courts (venue_id, organization_id, name, status) VALUES ($1, $2, 'C', $3)`, venue, testdb.OrgA, status); err != nil {
		t.Fatal(err)
	}
}

func venueAuditCount(t *testing.T, env *testdb.Env, action, target string) (n int) {
	t.Helper()
	if err := env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE action = $1 AND target_id = $2 AND actor_id = $3`, action, target, venueActor).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func TestVenueCanTransition_AllSixtyFourPairs(t *testing.T) {
	allowed := map[[2]string]bool{
		{"draft", "pending_review"}: true, {"pending_review", "approved"}: true, {"pending_review", "rejected"}: true,
		{"rejected", "draft"}: true, {"approved", "published"}: true, {"published", "unpublished"}: true,
		{"unpublished", "published"}: true, {"approved", "suspended"}: true, {"published", "suspended"}: true,
		{"unpublished", "suspended"}: true, {"suspended", "unpublished"}: true, {"approved", "pending_review"}: true,
		{"published", "pending_review"}: true, {"unpublished", "pending_review"}: true,
	}
	n := 0
	for _, from := range venueStatuses {
		for _, to := range venueStatuses {
			n++
			if got := VenueCanTransition(from, to); got != allowed[[2]string{from, to}] {
				t.Errorf("%s -> %s: got %v", from, to, got)
			}
		}
	}
	if n != 64 {
		t.Fatalf("%d pairs", n)
	}
	if VenueCanTransition("draft", "nonsense") || VenueCanTransition("", "draft") {
		t.Error("unknown statuses are never allowed")
	}
}

func TestValidateTimezone(t *testing.T) {
	for _, ok := range []string{"Asia/Bangkok", "UTC", "Europe/London"} {
		if err := ValidateTimezone(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "Local", "../x", "Asia/Bangkok ", " Asia/Bangkok", `Asia\Bangkok`, "Nowhere/City", strings.Repeat("a", 500)} {
		if err := ValidateTimezone(bad); !errors.Is(err, ErrVenueInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestValidateVenuePolicy_Bounds(t *testing.T) {
	for name, c := range map[string]struct {
		mut   func(*VenuePolicy)
		field string
		ok    bool
	}{
		"slot 15":     {func(p *VenuePolicy) { p.SlotMinutes = 15 }, "", true},
		"slot 240":    {func(p *VenuePolicy) { p.SlotMinutes = 240 }, "", true},
		"slot 14":     {func(p *VenuePolicy) { p.SlotMinutes = 14 }, "slot_minutes", false},
		"slot 241":    {func(p *VenuePolicy) { p.SlotMinutes = 241 }, "slot_minutes", false},
		"horizon 1":   {func(p *VenuePolicy) { p.BookingHorizonDays = 1 }, "", true},
		"horizon 365": {func(p *VenuePolicy) { p.BookingHorizonDays = 365 }, "", true},
		"horizon 0":   {func(p *VenuePolicy) { p.BookingHorizonDays = 0 }, "booking_horizon_days", false},
		"horizon 366": {func(p *VenuePolicy) { p.BookingHorizonDays = 366 }, "booking_horizon_days", false},
		"ttl 60":      {func(p *VenuePolicy) { p.HoldTTLSeconds = 60 }, "", true},
		"ttl 3600":    {func(p *VenuePolicy) { p.HoldTTLSeconds = 3600 }, "", true},
		"ttl 59":      {func(p *VenuePolicy) { p.HoldTTLSeconds = 59 }, "hold_ttl_seconds", false},
		"ttl 3601":    {func(p *VenuePolicy) { p.HoldTTLSeconds = 3601 }, "hold_ttl_seconds", false},
		"buffer 0":    {func(p *VenuePolicy) { p.BufferMinutes = 0 }, "", true},
		"buffer 120":  {func(p *VenuePolicy) { p.BufferMinutes = 120 }, "", true},
		"buffer -1":   {func(p *VenuePolicy) { p.BufferMinutes = -1 }, "buffer_minutes", false},
		"buffer 121":  {func(p *VenuePolicy) { p.BufferMinutes = 121 }, "buffer_minutes", false},
	} {
		p := venueGoodPolicy()
		c.mut(&p)
		field, err := ValidateVenuePolicy(p)
		if c.ok != (err == nil) || field != c.field || (!c.ok && !errors.Is(err, ErrVenueInvalid)) {
			t.Errorf("%s: %q %v", name, field, err)
		}
	}
}

func TestCreateVenueDraft_BothRowsLiveInTheCallersTransaction(t *testing.T) {
	env := testdb.Setup(t)
	boom := errors.New("rollback on purpose")
	err := venueTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		v, err := CreateVenueDraft(ctx, tx, venueActor, NewVenueDraft{OrganizationID: testdb.OrgA, Name: "Gone Venue", Timezone: "Asia/Bangkok", Policy: venueGoodPolicy()})
		if err != nil || v.Status != "draft" || v.Version != 1 || v.Policy.SlotMinutes != 60 || v.Policy.VenueID != v.ID {
			t.Errorf("created: %+v %v", v, err)
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	var venues, policies, events int
	_ = env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM venues WHERE name = 'Gone Venue'`).Scan(&venues)
	_ = env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM venue_policies p LEFT JOIN venues v ON v.id = p.venue_id WHERE v.id IS NULL`).Scan(&policies)
	_ = env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE action = 'venue.create' AND actor_id = $1`, venueActor).Scan(&events)
	if venues != 0 || policies != 0 || events != 0 {
		t.Fatalf("a rolled back create left rows: %d %d %d", venues, policies, events)
	}
	for _, in := range []NewVenueDraft{
		{OrganizationID: testdb.OrgA, Name: " ", Timezone: "Asia/Bangkok", Policy: venueGoodPolicy()},
		{OrganizationID: testdb.OrgA, Name: strings.Repeat("x", 121), Timezone: "Asia/Bangkok", Policy: venueGoodPolicy()},
		{OrganizationID: testdb.OrgA, Name: "N", Timezone: "Local", Policy: venueGoodPolicy()},
		{OrganizationID: testdb.OrgA, Name: "N", Timezone: "Asia/Bangkok", Policy: VenuePolicy{}},
	} {
		err := venueTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
			_, err := CreateVenueDraft(ctx, tx, venueActor, in)
			return err
		})
		if !errors.Is(err, ErrVenueInvalid) {
			t.Errorf("%+v: %v", in, err)
		}
	}
}

func TestEditVenue_VersionAndRules(t *testing.T) {
	env := testdb.Setup(t)
	v := venueDraft(t, env, "Edit Me")
	edit := func(id string, version int, e VenueEdit) (VenueView, error) {
		var out VenueView
		err := venueTx(t, env, func(ctx context.Context, tx pgx.Tx) (err error) {
			out, err = EditVenue(ctx, tx, venueActor, id, version, e)
			return
		})
		return out, err
	}
	str := func(s string) *string { return &s }
	num := func(n int) *int { return &n }

	got, err := edit(v.ID, 1, VenueEdit{Name: str("  New Name "), SlotMinutes: num(30)})
	if err != nil || got.Name != "New Name" || got.Version != 2 || got.Policy.SlotMinutes != 30 || got.Policy.HoldTTLSeconds != 900 {
		t.Fatalf("edit: %+v %v", got, err)
	}
	if _, err := edit(v.ID, 1, VenueEdit{Name: str("Stale")}); !errors.Is(err, ErrVenueVersionConflict) {
		t.Errorf("stale version: %v", err)
	}
	if _, err := edit(v.ID, 2, VenueEdit{}); !errors.Is(err, ErrVenueInvalid) {
		t.Errorf("empty edit: %v", err)
	}
	if _, err := edit(v.ID, 2, VenueEdit{SlotMinutes: num(5)}); !errors.Is(err, ErrVenueInvalid) {
		t.Errorf("bad policy value: %v", err)
	}
	if _, err := edit("c0000000-0000-4000-8000-000000009399", 1, VenueEdit{Name: str("x")}); !errors.Is(err, ErrVenueNotFound) {
		t.Errorf("unknown venue: %v", err)
	}
	// timezone: only in draft or rejected
	if got, err = edit(v.ID, 2, VenueEdit{Timezone: str("Asia/Tokyo")}); err != nil || got.Timezone != "Asia/Tokyo" || got.Version != 3 {
		t.Fatalf("timezone in draft: %+v %v", got, err)
	}
	for _, st := range []string{"pending_review", "approved", "published", "unpublished", "suspended", "archived"} {
		venueSetStatus(t, env, v.ID, st)
		var version int
		_ = env.Owner.QueryRow(context.Background(), `SELECT version FROM venues WHERE id = $1`, v.ID).Scan(&version)
		if _, err := edit(v.ID, version, VenueEdit{Timezone: str("Asia/Bangkok")}); !errors.Is(err, ErrVenueTransition) {
			t.Errorf("timezone in %s: %v", st, err)
		}
		_ = env.Owner.QueryRow(context.Background(), `SELECT version FROM venues WHERE id = $1`, v.ID).Scan(&version)
		out, err := edit(v.ID, version, VenueEdit{Name: str("Renamed " + st)})
		if st == "archived" {
			if !errors.Is(err, ErrVenueTransition) {
				t.Errorf("archived edit: %v", err)
			}
			continue
		}
		if err != nil || out.Status != st || out.Name != "Renamed "+st {
			t.Errorf("name edit in %s: %+v %v", st, out, err)
		}
	}
	venueSetStatus(t, env, v.ID, "rejected")
	var version int
	_ = env.Owner.QueryRow(context.Background(), `SELECT version FROM venues WHERE id = $1`, v.ID).Scan(&version)
	if _, err := edit(v.ID, version, VenueEdit{Timezone: str("Asia/Bangkok")}); err != nil {
		t.Errorf("timezone in rejected: %v", err)
	}
}

func TestSubmitPublishUnpublish_StateAndReadiness(t *testing.T) {
	env := testdb.Setup(t)
	v := venueDraft(t, env, "Lifecycle")
	run := func(fn func(ctx context.Context, tx pgx.Tx, actor, id string) (VenueView, error)) (VenueView, error) {
		var out VenueView
		err := venueTx(t, env, func(ctx context.Context, tx pgx.Tx) (err error) { out, err = fn(ctx, tx, venueActor, v.ID); return })
		return out, err
	}
	notReady := func(err error, want string) {
		t.Helper()
		var nr *VenueNotReadyError
		if !errors.As(err, &nr) || !errors.Is(err, ErrVenueNotReady) || len(nr.Missing) != 1 || nr.Missing[0] != want {
			t.Errorf("want not ready %s, got %v", want, err)
		}
	}
	// submit: needs a non-archived court
	_, err := run(SubmitVenue)
	notReady(err, "courts")
	venueAddCourt(t, env, v.ID, "archived")
	_, err = run(SubmitVenue)
	notReady(err, "courts")
	venueAddCourt(t, env, v.ID, "draft")
	got, err := run(SubmitVenue)
	if err != nil || got.Status != "pending_review" || got.Version != 2 {
		t.Fatalf("submit: %+v %v", got, err)
	}
	if _, err := run(SubmitVenue); !errors.Is(err, ErrVenueTransition) {
		t.Errorf("submit twice: %v", err)
	}
	if _, err := run(PublishVenue); !errors.Is(err, ErrVenueTransition) {
		t.Errorf("publish from pending_review: %v", err)
	}
	if _, err := run(UnpublishVenue); !errors.Is(err, ErrVenueTransition) {
		t.Errorf("unpublish from pending_review: %v", err)
	}
	// publish: needs an active court
	venueSetStatus(t, env, v.ID, "approved")
	_, err = run(PublishVenue)
	notReady(err, "active_court")
	venueAddCourt(t, env, v.ID, "maintenance")
	_, err = run(PublishVenue)
	notReady(err, "active_court")
	venueAddCourt(t, env, v.ID, "active")
	var before int
	_ = env.Owner.QueryRow(context.Background(), `SELECT version FROM venues WHERE id = $1`, v.ID).Scan(&before)
	if got, err = run(PublishVenue); err != nil || got.Status != "published" || got.Version != before+1 {
		t.Fatalf("publish: %+v %v", got, err)
	}
	if got, err = run(UnpublishVenue); err != nil || got.Status != "unpublished" || got.Version != before+2 {
		t.Fatalf("unpublish: %+v %v", got, err)
	}
	if got, err = run(PublishVenue); err != nil || got.Status != "published" {
		t.Fatalf("republish: %+v %v", got, err)
	}
	for _, id := range []string{"c0000000-0000-4000-8000-000000009398"} {
		err := venueTx(t, env, func(ctx context.Context, tx pgx.Tx) error { _, err := SubmitVenue(ctx, tx, venueActor, id); return err })
		if !errors.Is(err, ErrVenueNotFound) {
			t.Errorf("unknown venue: %v", err)
		}
	}
}

func TestVenueAudit_OneEventEachWithActor(t *testing.T) {
	env := testdb.Setup(t)
	v := venueDraft(t, env, "Audited")
	str := func(s string) *string { return &s }
	num := func(n int) *int { return &n }
	step := func(fn func(ctx context.Context, tx pgx.Tx) error) {
		t.Helper()
		if err := venueTx(t, env, fn); err != nil {
			t.Fatal(err)
		}
	}
	step(func(ctx context.Context, tx pgx.Tx) error {
		_, err := EditVenue(ctx, tx, venueActor, v.ID, 1, VenueEdit{Name: str("Audited 2"), SlotMinutes: num(45)})
		return err
	})
	venueAddCourt(t, env, v.ID, "active")
	step(func(ctx context.Context, tx pgx.Tx) error {
		_, err := SubmitVenue(ctx, tx, venueActor, v.ID)
		return err
	})
	venueSetStatus(t, env, v.ID, "approved")
	step(func(ctx context.Context, tx pgx.Tx) error {
		_, err := PublishVenue(ctx, tx, venueActor, v.ID)
		return err
	})
	step(func(ctx context.Context, tx pgx.Tx) error {
		_, err := UnpublishVenue(ctx, tx, venueActor, v.ID)
		return err
	})
	for _, a := range []string{"venue.create", "venue.edit", "venue.submit", "venue.publish", "venue.unpublish"} {
		if n := venueAuditCount(t, env, a, v.ID); n != 1 {
			t.Errorf("%s: %d events", a, n)
		}
	}
	var detail string
	if err := env.Owner.QueryRow(context.Background(), `SELECT detail::text FROM audit_events WHERE action = 'venue.edit' AND target_id = $1`, v.ID).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(detail, "name") || !strings.Contains(detail, "slot_minutes") || strings.Contains(detail, "45") {
		t.Errorf("edit detail must list field names and not values: %s", detail)
	}
}

// Self-review finding: a venue made without a policy row (the seed and older tests do this) must still take a name
// edit; the policy is validated and written only when an edit carries policy values.
func TestEditVenue_NameOnlyOnAVenueWithoutPolicyRow(t *testing.T) {
	env := testdb.Setup(t)
	var id string
	err := venueTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		v, err := CreateVenue(ctx, tx, NewVenue{OrganizationID: testdb.OrgA, Name: "Seeded", Timezone: "Asia/Bangkok", Status: "draft"})
		id = v.ID
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	name := "Seeded Renamed"
	err = venueTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		got, err := EditVenue(ctx, tx, venueActor, id, 1, VenueEdit{Name: &name})
		if err == nil && (got.Name != name || got.Version != 2) {
			t.Errorf("edited: %+v", got)
		}
		return err
	})
	if err != nil {
		t.Fatalf("a name edit on a venue without a policy row: %v", err)
	}
	var n int
	_ = env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM venue_policies WHERE venue_id = $1`, id).Scan(&n)
	if n != 0 {
		t.Errorf("a name edit created %d policy rows", n)
	}
	slot := 30
	err = venueTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		_, err := EditVenue(ctx, tx, venueActor, id, 2, VenueEdit{SlotMinutes: &slot})
		return err
	})
	if !errors.Is(err, ErrVenueInvalid) {
		t.Errorf("a partial policy on a venue without one must be refused: %v", err)
	}
}
