package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"backspin/backend/internal/testfixture"
)

// Slice 27: PUT /courts/{id}/operating-hours (function hours.manage).

func (w *setupWorld) hoursPath(courtID string) string {
	return "/api/v1/courts/" + courtID + "/operating-hours"
}

func weekWindows(open, close string) []map[string]any {
	var ws []map[string]any
	for d := 0; d <= 6; d++ {
		ws = append(ws, map[string]any{"weekday": d, "open": open, "close": close})
	}
	return ws
}

// localDay is the date of t in the venue time zone, shifted by days.
func localDay(t time.Time, days int) string {
	return t.In(testfixture.BKK).AddDate(0, 0, days).Format("2006-01-02")
}

type hoursBody struct {
	CourtID       string `json:"court_id"`
	EffectiveFrom string `json:"effective_from"`
	Windows       []struct {
		Weekday int    `json:"weekday"`
		Open    string `json:"open"`
		Close   string `json:"close"`
	} `json:"windows"`
}

func (w *setupWorld) windowRows(t *testing.T, courtID string) int {
	t.Helper()
	var n int
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM court_operating_hours WHERE court_id = $1`, courtID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCourtHours_StaffWithTheFunctionReplaceHours(t *testing.T) {
	w := newSetupWorld(t)
	rowsBefore := w.windowRows(t, w.cA1)
	code, body := w.send(t, http.MethodPut, w.hoursPath(w.cA1), map[string]any{"windows": weekWindows("08:00", "20:00")}, w.hoursTok, "hr-key-00001")
	if code != http.StatusOK {
		t.Fatalf("replace: %d %s", code, body)
	}
	var got hoursBody
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	wantFrom := localDay(w.h.opts.Now(), 1)
	if got.CourtID != w.cA1 || got.EffectiveFrom != wantFrom || len(got.Windows) != 7 {
		t.Fatalf("response %s, want court %s from %s with 7 windows", body, w.cA1, wantFrom)
	}
	if w.windowRows(t, w.cA1) != rowsBefore+7 {
		t.Fatalf("window rows %d -> %d, want +7", rowsBefore, w.windowRows(t, w.cA1))
	}
	if w.auditCount(t, "court.hours_replace", w.cA1) != 1 {
		t.Fatal("no court.hours_replace event")
	}
	// the old windows were closed the day before, so history stays readable
	var closed int
	if err := w.h.env.Owner.QueryRow(context.Background(),
		`SELECT count(*) FROM court_operating_hours WHERE court_id = $1 AND local_open = '06:00' AND effective_to = $2::date - 1`, w.cA1, wantFrom).Scan(&closed); err != nil || closed != 7 {
		t.Fatalf("%d old windows closed the day before %s (%v), want 7", closed, wantFrom, err)
	}
	// the grid follows the new hours from that day: 12 hourly slots instead of 16
	resp, grid := do(t, w.h.app, http.MethodGet, "/api/v1/courts/"+w.cA1+"/availability?date="+tomorrowDate(), bearer(w.owner))
	var g struct {
		Slots []struct{} `json:"slots"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(grid, &g) != nil || len(g.Slots) != 12 {
		t.Fatalf("grid for the first new day: %d %s", resp.StatusCode, grid)
	}
}

func TestCourtHours_FunctionsAreSeparateAndOtherOrganizationIs404(t *testing.T) {
	w := newSetupWorld(t)
	body := map[string]any{"windows": weekWindows("08:00", "20:00")}
	before := w.denials(t)
	for name, tok := range map[string]string{"courts only": w.courtsTok, "desk": w.deskStaff, "manager of another venue": w.mgr2Tok} {
		if code, b := w.send(t, http.MethodPut, w.hoursPath(w.cA1), body, tok, "hr-key-sep-1"); code != http.StatusForbidden {
			t.Fatalf("%s: %d %s", name, code, b)
		}
	}
	if w.denials(t) != before+3 {
		t.Fatalf("denial events %d -> %d", before, w.denials(t))
	}
	c1, b1 := w.send(t, http.MethodPut, w.hoursPath(w.cB), body, w.owner, "hr-key-sep-2")
	c2, b2 := w.send(t, http.MethodPut, w.hoursPath(unknownCourt), body, w.owner, "hr-key-sep-3")
	if c1 != http.StatusNotFound || c2 != http.StatusNotFound || stable(t, b1) != stable(t, b2) {
		t.Fatalf("other organization %d %s, unknown %d %s", c1, b1, c2, b2)
	}
	if w.windowRows(t, w.cA1) != 7 || w.windowRows(t, w.cB) != 7 {
		t.Fatal("a refused request changed the windows")
	}
}

func TestCourtHours_TodayEarlierAndConflictingDatesAreRefused(t *testing.T) {
	w := newSetupWorld(t)
	now := w.h.opts.Now()
	put := func(from, key string) (int, []byte) {
		return w.send(t, http.MethodPut, w.hoursPath(w.cA1), map[string]any{"windows": weekWindows("08:00", "20:00"), "effective_from": from}, w.hoursTok, key)
	}
	rows := w.windowRows(t, w.cA1)
	for name, from := range map[string]string{"today": localDay(now, 0), "yesterday": localDay(now, -1)} {
		code, body := put(from, "hr-key-dt-"+name)
		fe := decodeError(t, body).FieldErrors
		if code != http.StatusUnprocessableEntity || len(fe) == 0 || fe[0].Field != "effective_from" {
			t.Fatalf("%s: %d %s", name, code, body)
		}
	}
	if code, body := put(localDay(now, 5), "hr-key-dt-5"); code != http.StatusOK {
		t.Fatalf("a change in five days: %d %s", code, body)
	}
	rows += 7
	for name, from := range map[string]string{"the same date twice": localDay(now, 5), "before the planned change": localDay(now, 2)} {
		code, body := put(from, "hr-key-cf-"+name[:4])
		if code != http.StatusConflict || decodeError(t, body).Code != "HOURS_CHANGE_CONFLICT" {
			t.Fatalf("%s: %d %s", name, code, body)
		}
	}
	if w.windowRows(t, w.cA1) != rows {
		t.Fatalf("refusals changed the windows: %d rows, want %d", w.windowRows(t, w.cA1), rows)
	}
	if code, body := put(localDay(now, 6), "hr-key-dt-6"); code != http.StatusOK {
		t.Fatalf("a change after the planned one: %d %s", code, body)
	}
}

func TestCourtHours_TomorrowIsTheVenueLocalDay(t *testing.T) {
	w := newSetupWorld(t)
	// 23:30 UTC on the day after tomorrow is 06:30 on the next day in Bangkok.
	late := time.Date(time.Now().UTC().Year(), time.Now().UTC().Month(), time.Now().UTC().Day(), 23, 30, 0, 0, time.UTC).AddDate(0, 0, 2)
	tok := w.at(t, late, "hours@example.com")
	code, body := w.send(t, http.MethodPut, w.hoursPath(w.cA1), map[string]any{"windows": weekWindows("08:00", "20:00")}, tok, "hr-key-tz-001")
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	var got hoursBody
	_ = json.Unmarshal(body, &got)
	if want := localDay(late, 1); got.EffectiveFrom != want {
		t.Fatalf("effective_from %s at %s UTC, want the venue-local tomorrow %s", got.EffectiveFrom, late.Format(time.RFC3339), want)
	}
	if utcTomorrow := late.AddDate(0, 0, 1).Format("2006-01-02"); got.EffectiveFrom == utcTomorrow {
		t.Fatalf("effective_from is the UTC tomorrow %s", utcTomorrow)
	}
}

func TestCourtHours_InvalidWindowsAre422(t *testing.T) {
	w := newSetupWorld(t)
	many := make([]map[string]any, 29)
	for i := range many {
		many[i] = map[string]any{"weekday": i % 7, "open": "06:00", "close": "07:00"}
	}
	cases := map[string]map[string]any{
		"empty":     {"windows": []map[string]any{}},
		"missing":   {},
		"overnight": {"windows": []map[string]any{{"weekday": 1, "open": "22:00", "close": "06:00"}}},
		"overlap":   {"windows": []map[string]any{{"weekday": 1, "open": "06:00", "close": "12:00"}, {"weekday": 1, "open": "11:00", "close": "13:00"}}},
		"bad time":  {"windows": []map[string]any{{"weekday": 1, "open": "6am", "close": "22:00"}}},
		"weekday 7": {"windows": []map[string]any{{"weekday": 7, "open": "06:00", "close": "22:00"}}},
		"29 items":  {"windows": many},
	}
	for name, body := range cases {
		code, b := w.send(t, http.MethodPut, w.hoursPath(w.cA1), body, w.hoursTok, "hr-key-iw-"+name[:3])
		fe := decodeError(t, b).FieldErrors
		if code != http.StatusUnprocessableEntity || len(fe) == 0 || fe[0].Field != "windows" {
			t.Errorf("%s: %d %s", name, code, b)
		}
	}
	code, b := w.send(t, http.MethodPut, w.hoursPath(w.cA1), map[string]any{"windows": weekWindows("08:00", "20:00"), "effective_from": "20-12-2026"}, w.hoursTok, "hr-key-iw-dt")
	if fe := decodeError(t, b).FieldErrors; code != http.StatusUnprocessableEntity || len(fe) == 0 || fe[0].Field != "effective_from" {
		t.Errorf("bad date: %d %s", code, b)
	}
	if w.windowRows(t, w.cA1) != 7 {
		t.Fatal("a refused request changed the windows")
	}
}

func TestCourtHours_NeedsAKeyAndStrictJSON(t *testing.T) {
	w := newSetupWorld(t)
	good := map[string]any{"windows": weekWindows("08:00", "20:00")}
	for _, key := range []string{"", "short-7"} {
		if code, b := w.send(t, http.MethodPut, w.hoursPath(w.cA1), good, w.hoursTok, key); code != http.StatusBadRequest {
			t.Errorf("key %q: %d %s", key, code, b)
		}
	}
	for name, raw := range map[string]string{
		"unknown field": `{"windows":[{"weekday":1,"open":"06:00","close":"22:00"}],"organization_id":"x"}`,
		"unknown inner": `{"windows":[{"weekday":1,"open":"06:00","close":"22:00","extra":1}]}`,
		"not json":      `nope`,
		"two objects":   `{"windows":[]}{"windows":[]}`,
	} {
		if code, b := w.send(t, http.MethodPut, w.hoursPath(w.cA1), raw, w.hoursTok, "hr-key-js-001"); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, code, b)
		}
	}
	if w.windowRows(t, w.cA1) != 7 {
		t.Fatal("a refused request changed the windows")
	}
}
