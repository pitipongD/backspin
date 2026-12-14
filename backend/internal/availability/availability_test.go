package availability

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/pricing"
)

var bkk = func() *time.Location {
	l, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		panic(err)
	}
	return l
}()

// now is 2026-12-30 12:30 in the venue; "tomorrow" 2026-12-31 is wholly in the future and inside the horizon.
var now = time.Date(2026, 12, 30, 12, 30, 0, 0, bkk)

func flat() []pricing.Rule {
	return []pricing.Rule{{ID: "flat", VenueID: "v", OrganizationID: "o", WeekdayMask: 127, FromMinute: 360, ToMinute: 1320, AmountMinor: 30000, Currency: "THB", PerMinutes: 60}}
}

func input(date string) Input {
	return Input{CourtID: "c", VenueID: "v", Date: date, Timezone: bkk,
		Policy:  occupancy.Policy{SlotMinutes: 60, BookingHorizonDays: 10, BufferMinutes: 15},
		Windows: []Window{{OpenMinute: 360, CloseMinute: 1320}}, Rules: flat(), Now: now}
}

func at(date string, hour int) time.Time {
	d, _ := time.ParseInLocation("2006-01-02", date, bkk)
	return time.Date(d.Year(), d.Month(), d.Day(), hour, 0, 0, 0, bkk)
}

func slotAt(t *testing.T, g Grid, date string, hour int) Slot {
	t.Helper()
	want := at(date, hour)
	for _, s := range g.Slots {
		if s.Start.Equal(want) {
			return s
		}
	}
	t.Fatalf("no slot starting %s", want)
	return Slot{}
}

func build(t *testing.T, in Input) Grid {
	t.Helper()
	g, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestBuild_SlotsFollowTheWindowsAndAlignment(t *testing.T) {
	g := build(t, input("2026-12-31"))
	if len(g.Slots) != 16 || !g.Slots[0].Start.Equal(at("2026-12-31", 6)) || !g.Slots[15].End.Equal(at("2026-12-31", 22)) {
		t.Fatalf("%d slots, first %v", len(g.Slots), g.Slots[0].Start)
	}
	for i := 1; i < len(g.Slots); i++ {
		if !g.Slots[i].Start.Equal(g.Slots[i-1].End) {
			t.Fatalf("gap or overlap before slot %d", i)
		}
	}
	if g.Timezone != "Asia/Bangkok" || g.Date != "2026-12-31" || g.SlotMinutes != 60 || g.CourtID != "c" || g.VenueID != "v" {
		t.Fatalf("grid header %+v", g)
	}
	in := input("2026-12-31")
	in.Windows = []Window{{OpenMinute: 390, CloseMinute: 600}} // 06:30-10:00
	g = build(t, in)
	if len(g.Slots) != 3 || !g.Slots[0].Start.Equal(at("2026-12-31", 7)) || !g.Slots[2].End.Equal(at("2026-12-31", 10)) {
		t.Fatalf("aligned slots wrong: %d", len(g.Slots))
	}
}

func TestBuild_TwoWindowsAndEmptyDay(t *testing.T) {
	in := input("2026-12-31")
	in.Windows = []Window{{360, 720}, {840, 1320}}
	g := build(t, in)
	if len(g.Slots) != 14 {
		t.Fatalf("%d slots, want 6 + 8", len(g.Slots))
	}
	for _, s := range g.Slots {
		if h := s.Start.In(bkk).Hour(); h == 12 || h == 13 {
			t.Fatalf("slot in the gap at %d", h)
		}
	}
	in.Windows = nil
	g = build(t, in)
	if g.Slots == nil || len(g.Slots) != 0 {
		t.Fatalf("empty day: %#v", g.Slots)
	}
}

// @T1-AC-094
func TestBuild_PastAndHorizonBoundaries(t *testing.T) {
	g := build(t, input("2026-12-30"))
	if s := slotAt(t, g, "2026-12-30", 12); s.Available || s.Reason != "past" {
		t.Fatalf("12:00 today: %+v", s)
	}
	if s := slotAt(t, g, "2026-12-30", 13); !s.Available || s.Reason != "" {
		t.Fatalf("13:00 today: %+v", s)
	}
	g = build(t, input("2027-01-09")) // now + 10 days
	if s := slotAt(t, g, "2027-01-09", 12); !s.Available {
		t.Fatalf("12:00 on the horizon day must be offered: %+v", s)
	}
	if s := slotAt(t, g, "2027-01-09", 13); s.Available || s.Reason != "beyond_horizon" {
		t.Fatalf("13:00 on the horizon day: %+v", s)
	}
	for _, s := range build(t, input("2027-01-10")).Slots {
		if s.Reason != "beyond_horizon" {
			t.Fatalf("day after the horizon: %+v", s)
		}
	}
}

func TestBuild_NoPriceStillListedWithoutPrice(t *testing.T) {
	in := input("2026-12-31")
	in.Windows = []Window{{360, 1380}} // to 23:00, rules end at 22:00
	g := build(t, in)
	s := slotAt(t, g, "2026-12-31", 22)
	if s.Available || s.Reason != "no_price" || s.AmountMinor != nil {
		t.Fatalf("22:00: %+v", s)
	}
	s = slotAt(t, g, "2026-12-31", 21)
	if !s.Available || s.AmountMinor == nil || *s.AmountMinor != 30000 || s.Currency != "THB" {
		t.Fatalf("21:00: %+v", s)
	}
}

func TestBuild_PriceBandsAndPriceOnTakenSlot(t *testing.T) {
	in := input("2026-12-31")
	in.Rules = []pricing.Rule{
		{ID: "day", VenueID: "v", OrganizationID: "o", WeekdayMask: 127, FromMinute: 360, ToMinute: 1080, AmountMinor: 30000, Currency: "THB", PerMinutes: 60},
		{ID: "night", VenueID: "v", OrganizationID: "o", WeekdayMask: 127, FromMinute: 1080, ToMinute: 1320, AmountMinor: 40000, Currency: "THB", PerMinutes: 60},
	}
	to := at("2026-12-31", 19)
	in.Occupied = []Occupied{{From: at("2026-12-31", 18), To: to}}
	g := build(t, in)
	if p := *slotAt(t, g, "2026-12-31", 17).AmountMinor; p != 30000 {
		t.Fatalf("17:00 price %d", p)
	}
	s := slotAt(t, g, "2026-12-31", 18)
	if s.AmountMinor == nil || *s.AmountMinor != 40000 || s.Available || s.Reason != "occupied" {
		t.Fatalf("taken 18:00 slot: %+v", s)
	}
}

// @T1-AC-014
func TestBuild_BufferReachesIntoTheNextBooking(t *testing.T) {
	in := input("2026-12-31")
	// A 15:00-16:00 booking with its 15 minute turnover buffer is stored as [15:00, 16:15).
	in.Occupied = []Occupied{{From: at("2026-12-31", 15), To: at("2026-12-31", 16).Add(15 * time.Minute)}}
	g := build(t, in)
	want := map[int]bool{13: true, 14: false, 15: false, 16: false, 17: true}
	for h, avail := range want {
		if s := slotAt(t, g, "2026-12-31", h); s.Available != avail {
			t.Fatalf("%02d:00 available=%v reason=%q, want %v", h, s.Available, s.Reason, avail)
		}
	}
	if s := slotAt(t, g, "2026-12-31", 14); s.Reason != "occupied" {
		t.Fatalf("14:00 reason %q", s.Reason)
	}
}

// @T1-AC-235
func TestBuild_ExpiredHoldsAreFree(t *testing.T) {
	in := input("2026-12-31")
	plus, equal, minus := now.Add(time.Second), now, now.Add(-time.Second)
	row := func(h int, exp *time.Time) Occupied {
		return Occupied{From: at("2026-12-31", h), To: at("2026-12-31", h+1), ExpiresAt: exp}
	}
	in.Occupied = []Occupied{row(8, &plus), row(11, &equal), row(14, &minus), row(17, nil)}
	g := build(t, in)
	for h, avail := range map[int]bool{8: false, 11: false, 14: true, 17: false} {
		if s := slotAt(t, g, "2026-12-31", h); s.Available != avail {
			t.Fatalf("%02d:00 available=%v, want %v", h, s.Available, avail)
		}
	}
}

func TestBuild_ReasonsLeakNothing(t *testing.T) {
	in := input("2026-12-31")
	in.Occupied = []Occupied{{From: at("2026-12-31", 9), To: at("2026-12-31", 10)}}
	b, err := json.Marshal(build(t, in))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ToLower(string(b))
	for _, bad := range []string{"source", "booking", "user", "organization", "expires"} {
		if strings.Contains(text, bad) {
			t.Fatalf("grid JSON mentions %q: %s", bad, text[:200])
		}
	}
	var generic map[string]any
	_ = json.Unmarshal(b, &generic)
	for k := range generic {
		switch k {
		case "court_id", "venue_id", "timezone", "date", "slot_minutes", "slots":
		default:
			t.Fatalf("unexpected grid field %q", k)
		}
	}
}

func TestBuild_RejectsInvalidDate(t *testing.T) {
	for _, d := range []string{"2026-02-30", "2026-13-01", "", "tomorrow", "2026-1-5"} {
		if _, err := Build(input(d)); !errors.Is(err, ErrInvalidDate) {
			t.Fatalf("date %q: %v", d, err)
		}
	}
}

func TestBuild_OtherPricingErrorIsAnError(t *testing.T) {
	in := input("2026-12-31")
	in.Rules = append(flat(), pricing.Rule{ID: "dup", VenueID: "v", OrganizationID: "o", WeekdayMask: 127, FromMinute: 360, ToMinute: 1320, AmountMinor: 1, Currency: "THB", PerMinutes: 60})
	_, err := Build(in)
	if err == nil || errors.Is(err, pricing.ErrNoRule) || !errors.Is(err, pricing.ErrOverlap) {
		t.Fatalf("want an overlap error, got %v", err)
	}
}

// booking.Create prices a slot before it checks the policy, so a slot with no price and another problem is reported
// as no_price, exactly as the booking path would refuse it (found by the consistency test against booking.Create).
func TestBuild_NoPriceIsReportedBeforePolicyReasons(t *testing.T) {
	in := input("2027-01-10") // beyond the horizon
	in.Windows = []Window{{360, 1380}}
	g := build(t, in)
	if s := slotAt(t, g, "2027-01-10", 22); s.Reason != "no_price" {
		t.Fatalf("22:00 beyond the horizon and unpriced: %+v", s)
	}
	if s := slotAt(t, g, "2027-01-10", 21); s.Reason != "beyond_horizon" {
		t.Fatalf("21:00 beyond the horizon and priced: %+v", s)
	}
	in = input("2026-12-30") // today, 12:30
	in.Windows = []Window{{360, 1380}}
	g = build(t, in)
	if s := slotAt(t, g, "2026-12-30", 22); s.Reason != "no_price" {
		t.Fatalf("22:00 today: %+v", s)
	}
}
