package court

import (
	"errors"
	"testing"
)

func TestCourt_StatusTransitions(t *testing.T) {
	allowed := [][2]CourtStatus{
		{StatusDraft, StatusActive}, {StatusActive, StatusMaintenance}, {StatusMaintenance, StatusActive},
		{StatusActive, StatusSuspended}, {StatusSuspended, StatusActive},
		{StatusDraft, StatusArchived}, {StatusActive, StatusArchived}, {StatusMaintenance, StatusArchived},
		{StatusSuspended, StatusArchived},
	}
	for _, p := range allowed {
		if !CanTransition(p[0], p[1]) {
			t.Errorf("%s -> %s should be allowed", p[0], p[1])
		}
	}
	refused := [][2]CourtStatus{
		{StatusDraft, StatusMaintenance}, {StatusDraft, StatusSuspended}, {StatusMaintenance, StatusSuspended},
		{StatusSuspended, StatusMaintenance}, {StatusArchived, StatusActive}, {StatusArchived, StatusDraft},
		{StatusActive, StatusDraft}, {StatusActive, StatusActive}, {StatusArchived, StatusArchived},
	}
	for _, p := range refused {
		if CanTransition(p[0], p[1]) {
			t.Errorf("%s -> %s should be refused", p[0], p[1])
		}
	}
	if CanTransition("bogus", StatusActive) || CanTransition(StatusDraft, "bogus") {
		t.Error("unknown statuses must be refused")
	}
}

func TestCourt_ValidateWindows(t *testing.T) {
	ok := []Window{{Weekday: 1, Open: "06:00", Close: "22:00"}, {Weekday: 2, Open: "06:00", Close: "12:00"}, {Weekday: 2, Open: "13:00", Close: "22:00"}}
	if err := ValidateWindows(ok); err != nil {
		t.Fatalf("valid windows rejected: %v", err)
	}
	bad := map[string][]Window{
		"inverted":         {{Weekday: 1, Open: "22:00", Close: "06:00"}},
		"equal":            {{Weekday: 1, Open: "06:00", Close: "06:00"}},
		"overnight":        {{Weekday: 5, Open: "18:00", Close: "02:00"}},
		"overlap same day": {{Weekday: 1, Open: "06:00", Close: "14:00"}, {Weekday: 1, Open: "13:00", Close: "22:00"}},
		"bad weekday":      {{Weekday: 7, Open: "06:00", Close: "22:00"}},
		"bad time":         {{Weekday: 1, Open: "6am", Close: "22:00"}},
		"empty":            {},
	}
	for name, w := range bad {
		if err := ValidateWindows(w); !errors.Is(err, ErrInvalidWindows) {
			t.Errorf("%s: expected ErrInvalidWindows, got %v", name, err)
		}
	}
	adjacent := []Window{{Weekday: 1, Open: "06:00", Close: "12:00"}, {Weekday: 1, Open: "12:00", Close: "22:00"}}
	if err := ValidateWindows(adjacent); err != nil {
		t.Fatalf("adjacent half-open windows must be allowed: %v", err)
	}
}
