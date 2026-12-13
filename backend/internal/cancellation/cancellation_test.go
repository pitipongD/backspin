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
