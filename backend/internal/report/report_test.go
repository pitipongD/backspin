package report

import (
	"errors"
	"testing"
	"time"
)

func mustLoc(t *testing.T, n string) *time.Location {
	t.Helper()
	l, err := time.LoadLocation(n)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestDayWindow_Bangkok(t *testing.T) {
	from, to, err := dayWindow(mustLoc(t, "Asia/Bangkok"), "2026-12-24")
	if err != nil {
		t.Fatal(err)
	}
	if !from.Equal(time.Date(2026, 12, 23, 17, 0, 0, 0, time.UTC)) || !to.Equal(time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC)) {
		t.Fatalf("window = [%v, %v)", from.UTC(), to.UTC())
	}
}

func TestDayWindow_OtherZoneAndDSTDay(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	from, to, err := dayWindow(ny, "2026-03-08") // the US spring-forward day is 23 hours long
	if err != nil {
		t.Fatal(err)
	}
	if to.Sub(from) != 23*time.Hour {
		t.Fatalf("DST day length = %v", to.Sub(from))
	}
	from, to, _ = dayWindow(ny, "2026-12-24")
	if !from.Equal(time.Date(2026, 12, 24, 5, 0, 0, 0, time.UTC)) || to.Sub(from) != 24*time.Hour {
		t.Fatalf("winter window = [%v, %v)", from.UTC(), to.UTC())
	}
}

func TestDayWindow_RejectsBadDates(t *testing.T) {
	for _, d := range []string{"", "2026-13-01", "2026-02-30", "2026-1-1", "24/12/2026", "2026-12-24T00:00", " 2026-12-24"} {
		if _, _, err := dayWindow(time.UTC, d); !errors.Is(err, ErrInvalidDate) {
			t.Errorf("%q: want ErrInvalidDate, got %v", d, err)
		}
	}
}
