package occupancy

import (
	"errors"
	"testing"
	"time"
)

var bkk = func() *time.Location {
	l, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		panic(err)
	}
	return l
}()

func at(day, h, m int) time.Time { return time.Date(2026, 12, day, h, m, 0, 0, bkk) }

func policy() Policy {
	return Policy{SlotMinutes: 60, BookingHorizonDays: 10, BufferMinutes: 0, HoldTTL: 15 * time.Minute}
}

// @T1-AC-094
func TestValidateRequest_T1_AC_094(t *testing.T) {
	now := at(14, 9, 30) // Monday 2026-12-14 09:30 local
	cases := []struct {
		name       string
		start, end time.Time
		pol        Policy
		wantReason string // empty = valid
	}{
		{"valid hour", at(14, 10, 0), at(14, 11, 0), policy(), ""},
		{"valid two hours", at(14, 10, 0), at(14, 12, 0), policy(), ""},
		{"off increment start", at(14, 10, 30), at(14, 11, 30), policy(), "slot_alignment"},
		{"not a multiple of the slot", at(14, 10, 0), at(14, 10, 45), policy(), "duration"},
		{"shorter than a slot", at(14, 10, 0), at(14, 10, 0), policy(), "interval"},
		{"in the past", at(14, 9, 0), at(14, 10, 0), policy(), "past"},
		{"inside the horizon edge", at(24, 9, 0), at(24, 10, 0), policy(), ""}, // now + 10 days = 24th 09:30
		{"beyond the horizon", at(24, 10, 0), at(24, 11, 0), policy(), "horizon"},
		{"crosses local midnight", at(14, 23, 0), at(15, 1, 0), policy(), "crosses_midnight"},
		{"ends exactly at midnight", at(14, 23, 0), at(15, 0, 0), policy(), ""},
	}
	for _, c := range cases {
		err := ValidateRequest(c.pol, bkk, c.start, c.end, now)
		if c.wantReason == "" {
			if err != nil {
				t.Errorf("%s: unexpected error %v", c.name, err)
			}
			continue
		}
		var pe *PolicyError
		if !errors.As(err, &pe) || pe.Reason != c.wantReason {
			t.Errorf("%s: want reason %q, got %v", c.name, c.wantReason, err)
		}
	}
}

func TestPaddedRange_BufferIsTrailing(t *testing.T) {
	p := policy()
	p.BufferMinutes = 15
	lo, hi := PaddedRange(p, at(14, 10, 0), at(14, 11, 0))
	if !lo.Equal(at(14, 10, 0)) || !hi.Equal(at(14, 11, 15)) {
		t.Fatalf("buffer must pad the end only: %v %v", lo, hi)
	}
}
