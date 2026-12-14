// Package availability answers "what can be booked on this court on this day, and for how much" (T1-REQ-005,
// T1-AC-097, T1-AC-235). It is advisory (BR-003): the hold and the server quote decide. The grid reuses the booking
// rules instead of restating them: occupancy.ValidateRequest for past and horizon, occupancy.PaddedRange for the
// turnover buffer and pricing.Resolve for the price. A test books every slot of a mixed day to keep it honest.
package availability

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/pricing"
)

// ErrInvalidDate is returned for a date that is not a real calendar date written YYYY-MM-DD.
var ErrInvalidDate = errors.New("availability: date must be a real calendar date YYYY-MM-DD")

// Reasons a slot cannot be booked. Every occupancy state (hold, booking, blackout, tournament block) is "occupied":
// the grid never says who holds a slot.
const (
	ReasonPast          = "past"
	ReasonBeyondHorizon = "beyond_horizon"
	ReasonNoPrice       = "no_price"
	ReasonOccupied      = "occupied"
)

// Window is one operating window in venue-local minutes of the day (CloseMinute up to 1440).
type Window struct{ OpenMinute, CloseMinute int }

// Occupied is a stored occupancy range (already padded with the turnover buffer). ExpiresAt is nil for a row that
// is not a hold.
type Occupied struct {
	From, To  time.Time
	ExpiresAt *time.Time
}

// Slot is one bookable-looking interval of a court's day.
type Slot struct {
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	Available   bool      `json:"available"`
	Reason      string    `json:"reason,omitempty"`
	AmountMinor *int64    `json:"amount_minor,omitempty"`
	Currency    string    `json:"currency,omitempty"`
}

// Grid is the answer for one court and one venue-local date.
type Grid struct {
	CourtID     string `json:"court_id"`
	VenueID     string `json:"venue_id"`
	Timezone    string `json:"timezone"`
	Date        string `json:"date"`
	SlotMinutes int    `json:"slot_minutes"`
	Slots       []Slot `json:"slots"`
}

// Input is everything Build needs; Day loads it from the database.
type Input struct {
	CourtID, VenueID, Date string
	Timezone               *time.Location
	Policy                 occupancy.Policy
	Windows                []Window
	Occupied               []Occupied
	Rules                  []pricing.Rule
	Now                    time.Time
}

// Build computes the grid without touching a database.
func Build(in Input) (Grid, error) {
	day, err := time.Parse("2006-01-02", in.Date)
	if err != nil {
		return Grid{}, ErrInvalidDate
	}
	if in.Policy.SlotMinutes <= 0 || in.Timezone == nil {
		return Grid{}, errors.New("availability: slot length and timezone are required")
	}
	g := Grid{CourtID: in.CourtID, VenueID: in.VenueID, Timezone: in.Timezone.String(), Date: in.Date,
		SlotMinutes: in.Policy.SlotMinutes, Slots: []Slot{}}
	local := func(minute int) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(), minute/60, minute%60, 0, 0, in.Timezone)
	}
	windows := append([]Window(nil), in.Windows...)
	sort.Slice(windows, func(i, j int) bool { return windows[i].OpenMinute < windows[j].OpenMinute })
	seen := map[int]bool{}
	step := in.Policy.SlotMinutes
	for _, w := range windows {
		first := (w.OpenMinute + step - 1) / step * step
		for m := first; m+step <= w.CloseMinute; m += step {
			if seen[m] {
				continue
			}
			seen[m] = true
			s, err := slot(in, local(m), local(m+step))
			if err != nil {
				return Grid{}, err
			}
			g.Slots = append(g.Slots, s)
		}
	}
	return g, nil
}

// slot decides one slot in the order booking.Create refuses a request: price first, then the venue policy (past,
// horizon), then occupancy. The same order keeps the reason equal to the one the booking path would give.
func slot(in Input, start, end time.Time) (Slot, error) {
	s := Slot{Start: start, End: end}
	lines, total, err := pricing.Resolve(in.Rules, in.CourtID, start, end, in.Timezone)
	switch {
	case err == nil:
		s.AmountMinor, s.Currency = &total, lines[0].Currency
	case errors.Is(err, pricing.ErrNoRule):
		s.Reason = ReasonNoPrice
		return s, nil
	default:
		return Slot{}, err
	}
	if err := occupancy.ValidateRequest(in.Policy, in.Timezone, start, end, in.Now); err != nil {
		var pe *occupancy.PolicyError
		switch {
		case !errors.As(err, &pe):
			return Slot{}, err
		case pe.Reason == "past":
			s.Reason = ReasonPast
		case pe.Reason == "horizon":
			s.Reason = ReasonBeyondHorizon
		default:
			return Slot{}, fmt.Errorf("availability: unexpected policy result for a generated slot: %w", err)
		}
		return s, nil
	}
	if taken(in, start, end) {
		s.Reason = ReasonOccupied
		return s, nil
	}
	s.Available = true
	return s, nil
}

// taken reports whether the slot's padded range overlaps a row that is not an expired hold (an expired hold is
// free, T1-AC-235; a hold expiring exactly now is still live, as in occupancy.CreateHold).
func taken(in Input, start, end time.Time) bool {
	lo, hi := occupancy.PaddedRange(in.Policy, start, end)
	for _, o := range in.Occupied {
		if o.ExpiresAt != nil && o.ExpiresAt.Before(in.Now) {
			continue
		}
		if lo.Before(o.To) && o.From.Before(hi) {
			return true
		}
	}
	return false
}
