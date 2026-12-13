package refund

import (
	"errors"
	"math/rand"
	"strings"
	"testing"
	"time"

	"backspin/backend/internal/cancellation"
)

var start = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

func policy() *cancellation.Policy {
	return &cancellation.Policy{
		ID: "p", Version: 2,
		CustomerTiers:            []cancellation.Tier{{MinHoursBefore: 48, RefundPercent: 100}, {MinHoursBefore: 24, RefundPercent: 50}, {MinHoursBefore: 0, RefundPercent: 10}},
		VenueCancelRefundPercent: 100,
	}
}

func TestCalculate_Boundaries(t *testing.T) {
	cases := []struct {
		name    string
		before  time.Duration
		paid    int64
		percent int
		amount  int64
	}{
		{"exactly 48h", 48 * time.Hour, 60000, 100, 60000},
		{"one second inside 48h", 48*time.Hour - time.Second, 60000, 50, 30000},
		{"exactly 24h", 24 * time.Hour, 60000, 50, 30000},
		{"one second inside 24h", 24*time.Hour - time.Second, 60000, 10, 6000},
		{"at start", 0, 60000, 10, 6000},
		{"after start", -time.Minute, 60000, 0, 0},
		{"far ahead", 30 * 24 * time.Hour, 60000, 100, 60000},
		{"one satang at 50 percent rounds half up", 30 * time.Hour, 1, 50, 1},
		{"three satang at 50 percent rounds half up", 30 * time.Hour, 3, 50, 2},
		{"odd amount at 10 percent", time.Hour, 12345, 10, 1235},
	}
	for _, c := range cases {
		r, err := Calculate(policy(), Customer, start, start.Add(-c.before), c.paid)
		if err != nil || r.Percent != c.percent || r.AmountMinor != c.amount {
			t.Errorf("%s: got %+v %v, want percent %d amount %d", c.name, r, err, c.percent, c.amount)
		}
	}
}

func TestCalculate_VenueInitiatedUsesVenuePercent(t *testing.T) {
	p := policy()
	p.VenueCancelRefundPercent = 80
	r, err := Calculate(p, Venue, start, start.Add(-time.Minute), 10000)
	if err != nil || r.Percent != 80 || r.AmountMinor != 8000 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestCalculate_NoTierReachedGivesZero(t *testing.T) {
	p := &cancellation.Policy{Version: 1, CustomerTiers: []cancellation.Tier{{MinHoursBefore: 24, RefundPercent: 100}}, VenueCancelRefundPercent: 100}
	r, err := Calculate(p, Customer, start, start.Add(-2*time.Hour), 5000)
	if err != nil || r.AmountMinor != 0 || r.Percent != 0 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestCalculate_Errors(t *testing.T) {
	if _, err := Calculate(nil, Customer, start, start, 100); !errors.Is(err, ErrNoPolicy) {
		t.Fatalf("nil policy: %v", err)
	}
	for _, paid := range []int64{0, -5} {
		if _, err := Calculate(policy(), Customer, start, start, paid); !errors.Is(err, ErrInvalidAmount) {
			t.Fatalf("paid %d: %v", paid, err)
		}
	}
	if _, err := Calculate(policy(), Initiator("alien"), start, start, 100); !errors.Is(err, ErrInvalidInitiator) {
		t.Fatalf("initiator: %v", err)
	}
}

// @T1-AC-019
func TestCalculate_T1_AC_019_ExplainableAndMatchesSnapshot(t *testing.T) {
	p := policy()
	// The calculation must work from the stored snapshot, not from the live policy.
	snap, err := cancellation.ParseSnapshot(p.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	r, err := Calculate(snap, Customer, start, start.Add(-30*time.Hour), 60000)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"version 2", "30 hours", "50 percent", "300.00", "600.00"} {
		if !strings.Contains(r.Explanation, want) {
			t.Errorf("explanation %q does not mention %q", r.Explanation, want)
		}
	}
	again, _ := Calculate(snap, Customer, start, start.Add(-30*time.Hour), 60000)
	if again != r {
		t.Fatal("the calculation is not deterministic")
	}
}

func TestCalculate_Properties(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	p := policy()
	for i := 0; i < 10000; i++ {
		paid := rng.Int63n(100_000_000) + 1
		h1 := time.Duration(rng.Int63n(200*3600)) * time.Second
		h2 := h1 + time.Duration(rng.Int63n(100*3600))*time.Second // more time remaining
		a, err1 := Calculate(p, Customer, start, start.Add(-h1), paid)
		b, err2 := Calculate(p, Customer, start, start.Add(-h2), paid)
		if err1 != nil || err2 != nil {
			t.Fatal(err1, err2)
		}
		if a.AmountMinor < 0 || a.AmountMinor > paid || b.AmountMinor > paid {
			t.Fatalf("amount out of range: paid %d got %d %d", paid, a.AmountMinor, b.AmountMinor)
		}
		if b.AmountMinor < a.AmountMinor {
			t.Fatalf("more notice gave a smaller refund: %d h->%d, %d h->%d", h1/time.Hour, a.AmountMinor, h2/time.Hour, b.AmountMinor)
		}
	}
	// Very large amounts do not overflow.
	r, err := Calculate(p, Customer, start, start.Add(-100*time.Hour), 9_000_000_000_000_000_000)
	if err != nil || r.AmountMinor != 9_000_000_000_000_000_000 {
		t.Fatalf("large amount: %+v %v", r, err)
	}
}
