package pricing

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

// at builds a venue-local instant on Monday 2026-12-14 (weekday 1).
func at(h, m int) time.Time { return time.Date(2026, 12, 14, h, m, 0, 0, bkk) }

const all = 127

// Test data only: a day band and a night band with an 18:00 boundary. Real Troops values live in the database.
func dayNight() []Rule {
	return []Rule{
		{ID: "venue-day", VenueID: "v", WeekdayMask: all, FromMinute: 6 * 60, ToMinute: 18 * 60, AmountMinor: 30000, Currency: "THB", PerMinutes: 60},
		{ID: "venue-night", VenueID: "v", WeekdayMask: all, FromMinute: 18 * 60, ToMinute: 22 * 60, AmountMinor: 40000, Currency: "THB", PerMinutes: 60},
	}
}

func TestResolve_SplitsAtBandBoundary(t *testing.T) {
	lines, total, err := Resolve(dayNight(), "c1", at(17, 0), at(19, 0), bkk)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].RuleID != "venue-day" || lines[1].RuleID != "venue-night" {
		t.Fatalf("expected a day line then a night line, got %+v", lines)
	}
	if lines[0].AmountMinor != 30000 || lines[1].AmountMinor != 40000 || total != 70000 {
		t.Fatalf("amounts %+v total %d", lines, total)
	}
}

func TestResolve_ExactlyAtBoundary(t *testing.T) {
	lines, total, err := Resolve(dayNight(), "c1", at(18, 0), at(19, 0), bkk)
	if err != nil || len(lines) != 1 || lines[0].RuleID != "venue-night" || total != 40000 {
		t.Fatalf("18:00-19:00 must be one night line: %+v %d %v", lines, total, err)
	}
	lines, total, err = Resolve(dayNight(), "c1", at(17, 0), at(18, 0), bkk)
	if err != nil || len(lines) != 1 || lines[0].RuleID != "venue-day" || total != 30000 {
		t.Fatalf("17:00-18:00 must be one day line: %+v %d %v", lines, total, err)
	}
}

func TestResolve_DR28_CourtRuleBeatsVenueRule(t *testing.T) {
	rules := append(dayNight(), Rule{ID: "court-day", VenueID: "v", CourtID: "c1", WeekdayMask: all, FromMinute: 6 * 60, ToMinute: 18 * 60, AmountMinor: 50000, Currency: "THB", PerMinutes: 60})
	_, total, err := Resolve(rules, "c1", at(10, 0), at(11, 0), bkk)
	if err != nil || total != 50000 {
		t.Fatalf("court rule must win on its court: %d %v", total, err)
	}
	_, total, err = Resolve(rules, "c2", at(10, 0), at(11, 0), bkk)
	if err != nil || total != 30000 {
		t.Fatalf("other courts use the venue rule: %d %v", total, err)
	}
}

func TestResolve_DR28_DateRangeBeatsWeeklyPattern(t *testing.T) {
	d := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	rules := append(dayNight(), Rule{ID: "holiday", VenueID: "v", WeekdayMask: all, FromMinute: 6 * 60, ToMinute: 22 * 60, DateFrom: &d, DateTo: &d, AmountMinor: 60000, Currency: "THB", PerMinutes: 60})
	_, total, err := Resolve(rules, "c1", at(10, 0), at(11, 0), bkk)
	if err != nil || total != 60000 {
		t.Fatalf("date-range rule must win on its date: %d %v", total, err)
	}
	next := func(h int) time.Time { return time.Date(2026, 12, 15, h, 0, 0, 0, bkk) }
	_, total, err = Resolve(rules, "c1", next(10), next(11), bkk)
	if err != nil || total != 30000 {
		t.Fatalf("weekly rule applies on other dates: %d %v", total, err)
	}
}

func TestResolve_WeekdayMask(t *testing.T) {
	weekdays := []Rule{{ID: "wk", VenueID: "v", WeekdayMask: 0b0111110, FromMinute: 360, ToMinute: 1320, AmountMinor: 1, Currency: "THB", PerMinutes: 60}}
	if _, _, err := Resolve(weekdays, "c", at(10, 0), at(11, 0), bkk); err != nil { // Monday
		t.Fatalf("Monday must be priced: %v", err)
	}
	sunday := time.Date(2026, 12, 13, 10, 0, 0, 0, bkk)
	if _, _, err := Resolve(weekdays, "c", sunday, sunday.Add(time.Hour), bkk); !errors.Is(err, ErrNoRule) {
		t.Fatalf("Sunday has no rule: %v", err)
	}
}

func TestResolve_NoRuleIsError(t *testing.T) {
	if _, _, err := Resolve(dayNight(), "c1", at(22, 0), at(23, 0), bkk); !errors.Is(err, ErrNoRule) {
		t.Fatalf("after closing: %v", err)
	}
	if _, _, err := Resolve(dayNight(), "c1", at(21, 0), at(23, 0), bkk); !errors.Is(err, ErrNoRule) {
		t.Fatalf("partly uncovered must fail, not under-charge: %v", err)
	}
	if _, _, err := Resolve(nil, "c1", at(10, 0), at(11, 0), bkk); !errors.Is(err, ErrNoRule) {
		t.Fatalf("no rules: %v", err)
	}
}

func TestResolve_InvalidInterval(t *testing.T) {
	for name, iv := range map[string][2]time.Time{
		"equal":    {at(10, 0), at(10, 0)},
		"inverted": {at(11, 0), at(10, 0)},
		"seconds":  {at(10, 0).Add(30 * time.Second), at(11, 0)},
	} {
		if _, _, err := Resolve(dayNight(), "c1", iv[0], iv[1], bkk); !errors.Is(err, ErrInvalidInterval) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestResolve_RoundsHalfUpPerLine(t *testing.T) {
	r := []Rule{{ID: "r", VenueID: "v", WeekdayMask: all, FromMinute: 0, ToMinute: 1440, AmountMinor: 100, Currency: "THB", PerMinutes: 60}}
	_, total, err := Resolve(r, "c", at(10, 0), at(10, 1), bkk) // 100/60 = 1.67 -> 2
	if err != nil || total != 2 {
		t.Fatalf("1 minute: %d %v", total, err)
	}
	_, total, err = Resolve(r, "c", at(10, 0), at(10, 40), bkk) // 66.67 -> 67
	if err != nil || total != 67 {
		t.Fatalf("40 minutes: %d %v", total, err)
	}
}

func TestResolve_CurrencyMismatch(t *testing.T) {
	rules := dayNight()
	rules[1].Currency = "USD"
	if _, _, err := Resolve(rules, "c1", at(17, 0), at(19, 0), bkk); !errors.Is(err, ErrCurrencyMismatch) {
		t.Fatalf("mixed currencies in one quote: %v", err)
	}
}

// @T1-AC-098
func TestResolve_T1_AC_098_NeverNegative(t *testing.T) {
	free := []Rule{{ID: "free", VenueID: "v", WeekdayMask: all, FromMinute: 0, ToMinute: 1440, AmountMinor: 0, Currency: "THB", PerMinutes: 60}}
	_, total, err := Resolve(free, "c", at(10, 0), at(11, 0), bkk)
	if err != nil || total != 0 {
		t.Fatalf("an explicitly free rule gives zero: %d %v", total, err)
	}
	neg := Rule{ID: "neg", VenueID: "v", WeekdayMask: all, FromMinute: 0, ToMinute: 1440, AmountMinor: -1, Currency: "THB", PerMinutes: 60}
	if err := ValidatePublish(nil, neg); !errors.Is(err, ErrInvalidRule) {
		t.Fatalf("negative amount must be rejected at publish: %v", err)
	}
}

func TestValidatePublish_EqualSpecificityOverlapRejected(t *testing.T) {
	existing := dayNight()
	overlap := Rule{ID: "x", VenueID: "v", WeekdayMask: all, FromMinute: 17 * 60, ToMinute: 19 * 60, AmountMinor: 1, Currency: "THB", PerMinutes: 60}
	if err := ValidatePublish(existing, overlap); !errors.Is(err, ErrOverlap) {
		t.Fatalf("same specificity overlap must be rejected: %v", err)
	}
	adjacent := Rule{ID: "y", VenueID: "v", WeekdayMask: all, FromMinute: 22 * 60, ToMinute: 23 * 60, AmountMinor: 1, Currency: "THB", PerMinutes: 60}
	if err := ValidatePublish(existing, adjacent); err != nil {
		t.Fatalf("adjacent half-open windows are not an overlap: %v", err)
	}
	moreSpecific := Rule{ID: "z", VenueID: "v", CourtID: "c1", WeekdayMask: all, FromMinute: 17 * 60, ToMinute: 19 * 60, AmountMinor: 1, Currency: "THB", PerMinutes: 60}
	if err := ValidatePublish(existing, moreSpecific); err != nil {
		t.Fatalf("a more specific rule may overlap a venue rule: %v", err)
	}
	otherWeekday := Rule{ID: "w", VenueID: "v", WeekdayMask: 0, FromMinute: 17 * 60, ToMinute: 19 * 60, AmountMinor: 1, Currency: "THB", PerMinutes: 60}
	if err := ValidatePublish(existing, otherWeekday); !errors.Is(err, ErrInvalidRule) {
		t.Fatalf("empty weekday mask is invalid: %v", err)
	}
}
