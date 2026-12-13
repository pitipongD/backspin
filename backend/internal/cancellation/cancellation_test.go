package cancellation

import (
	"encoding/json"
	"errors"
	"testing"
)

func pol(tiers ...Tier) Policy {
	return Policy{VenueID: "v", OrganizationID: "o", CustomerTiers: tiers, VenueCancelRefundPercent: 100}
}

func TestValidate(t *testing.T) {
	good := pol(Tier{24, 100}, Tier{2, 50}, Tier{0, 0})
	if err := Validate(good); err != nil {
		t.Fatalf("valid policy rejected: %v", err)
	}
	bad := map[string]Policy{
		"no tiers":          pol(),
		"ascending":         pol(Tier{0, 0}, Tier{24, 100}),
		"equal hours":       pol(Tier{24, 100}, Tier{24, 50}),
		"negative hours":    pol(Tier{-1, 100}),
		"percent over 100":  pol(Tier{24, 101}),
		"negative percent":  pol(Tier{24, -1}),
		"venue percent":     {VenueID: "v", OrganizationID: "o", CustomerTiers: []Tier{{0, 0}}, VenueCancelRefundPercent: 101},
		"venue percent neg": {VenueID: "v", OrganizationID: "o", CustomerTiers: []Tier{{0, 0}}, VenueCancelRefundPercent: -1},
	}
	for name, p := range bad {
		if err := Validate(p); !errors.Is(err, ErrInvalidPolicy) {
			t.Errorf("%s: want ErrInvalidPolicy, got %v", name, err)
		}
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	p := pol(Tier{24, 100}, Tier{0, 20})
	p.ID, p.Version = "id-1", 3
	got, err := ParseSnapshot(p.Snapshot())
	if err != nil || got == nil {
		t.Fatalf("parse: %v %v", got, err)
	}
	if got.Version != 3 || got.ID != "id-1" || len(got.CustomerTiers) != 2 || got.CustomerTiers[1].RefundPercent != 20 || got.VenueCancelRefundPercent != 100 {
		t.Fatalf("round trip lost data: %+v", got)
	}
}

func TestSnapshotNotDefined(t *testing.T) {
	got, err := ParseSnapshot(NotDefined)
	if err != nil || got != nil {
		t.Fatalf("not_defined must parse to nil: %v %v", got, err)
	}
	if _, err := ParseSnapshot(json.RawMessage(`{"version": "x"}`)); err == nil {
		t.Fatal("a malformed snapshot was accepted")
	}
	if _, err := ParseSnapshot(json.RawMessage(`"something else"`)); err == nil {
		t.Fatal("an unknown string snapshot was accepted")
	}
}

func ip(n int) *int { return &n }

func TestValidate_RescheduleValues(t *testing.T) {
	base := pol(Tier{0, 0})
	ok := base
	ok.RescheduleLimit, ok.RescheduleNoticeHours = ip(1), ip(24)
	if err := Validate(ok); err != nil {
		t.Fatalf("valid reschedule values rejected: %v", err)
	}
	for name, mod := range map[string]func(p *Policy){
		"only limit":      func(p *Policy) { p.RescheduleLimit = ip(1) },
		"only notice":     func(p *Policy) { p.RescheduleNoticeHours = ip(24) },
		"negative limit":  func(p *Policy) { p.RescheduleLimit, p.RescheduleNoticeHours = ip(-1), ip(24) },
		"negative notice": func(p *Policy) { p.RescheduleLimit, p.RescheduleNoticeHours = ip(1), ip(-1) },
	} {
		p := base
		mod(&p)
		if err := Validate(p); !errors.Is(err, ErrInvalidPolicy) {
			t.Errorf("%s: want ErrInvalidPolicy, got %v", name, err)
		}
	}
}

func TestCanReschedule(t *testing.T) {
	p := pol(Tier{0, 0})
	if p.CanReschedule() {
		t.Error("no values must not allow reschedule")
	}
	p.RescheduleLimit, p.RescheduleNoticeHours = ip(0), ip(24)
	if p.CanReschedule() {
		t.Error("limit 0 must not allow reschedule")
	}
	p.RescheduleLimit = ip(1)
	if !p.CanReschedule() {
		t.Error("limit 1 with notice must allow reschedule")
	}
}

func TestSnapshotRescheduleRoundTripAndOldFormat(t *testing.T) {
	p := pol(Tier{0, 0})
	p.ID, p.Version = "id", 4
	p.RescheduleLimit, p.RescheduleNoticeHours = ip(1), ip(24)
	got, err := ParseSnapshot(p.Snapshot())
	if err != nil || got == nil || !got.CanReschedule() || *got.RescheduleLimit != 1 || *got.RescheduleNoticeHours != 24 {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	// A snapshot written before this slice has no reschedule fields.
	old := json.RawMessage(`{"policy_id":"x","version":1,"customer_tiers":[{"min_hours_before":0,"refund_percent":0}],"venue_cancel_refund_percent":100}`)
	got, err = ParseSnapshot(old)
	if err != nil || got == nil || got.CanReschedule() || got.RescheduleLimit != nil {
		t.Fatalf("old format: %+v %v", got, err)
	}
	// A half-written snapshot is invalid, not silently "no reschedule".
	bad := json.RawMessage(`{"policy_id":"x","version":1,"customer_tiers":[{"min_hours_before":0,"refund_percent":0}],"venue_cancel_refund_percent":100,"reschedule_limit":1}`)
	if _, err := ParseSnapshot(bad); !errors.Is(err, ErrInvalidPolicy) {
		t.Fatalf("half-set snapshot: %v", err)
	}
}

func TestValidate_CheckInWindow(t *testing.T) {
	base := pol(Tier{0, 0})
	ok := base
	ok.CheckInOpensMinutes, ok.CheckInClosesMinutes = ip(30), ip(15)
	if err := Validate(ok); err != nil {
		t.Fatalf("valid window rejected: %v", err)
	}
	for name, mod := range map[string]func(p *Policy){
		"only opens":      func(p *Policy) { p.CheckInOpensMinutes = ip(30) },
		"only closes":     func(p *Policy) { p.CheckInClosesMinutes = ip(15) },
		"negative opens":  func(p *Policy) { p.CheckInOpensMinutes, p.CheckInClosesMinutes = ip(-1), ip(15) },
		"negative closes": func(p *Policy) { p.CheckInOpensMinutes, p.CheckInClosesMinutes = ip(30), ip(-1) },
	} {
		p := base
		mod(&p)
		if err := Validate(p); !errors.Is(err, ErrInvalidPolicy) {
			t.Errorf("%s: want ErrInvalidPolicy, got %v", name, err)
		}
	}
}

func TestSnapshotCheckInWindowRoundTripAndOldFormat(t *testing.T) {
	p := pol(Tier{0, 0})
	p.ID, p.Version = "id", 5
	if p.HasCheckInWindow() {
		t.Fatal("no window set")
	}
	p.CheckInOpensMinutes, p.CheckInClosesMinutes = ip(30), ip(15)
	got, err := ParseSnapshot(p.Snapshot())
	if err != nil || got == nil || !got.HasCheckInWindow() || *got.CheckInOpensMinutes != 30 || *got.CheckInClosesMinutes != 15 {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	old := json.RawMessage(`{"policy_id":"x","version":1,"customer_tiers":[{"min_hours_before":0,"refund_percent":0}],"venue_cancel_refund_percent":100}`)
	got, err = ParseSnapshot(old)
	if err != nil || got == nil || got.HasCheckInWindow() {
		t.Fatalf("old format: %+v %v", got, err)
	}
	bad := json.RawMessage(`{"policy_id":"x","version":1,"customer_tiers":[{"min_hours_before":0,"refund_percent":0}],"venue_cancel_refund_percent":100,"check_in_opens_minutes_before":30}`)
	if _, err := ParseSnapshot(bad); !errors.Is(err, ErrInvalidPolicy) {
		t.Fatalf("half-set snapshot: %v", err)
	}
}
