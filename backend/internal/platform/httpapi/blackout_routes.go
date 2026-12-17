package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/membership"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/payment"
)

// Slice 29: venue staff close a court for an interval, list the closures and lift one (function blackouts.manage).
// Bookings inside a blackout are reported and left alone (T1-AC-010) unless the caller asks for them to be cancelled
// (slice 31, the DR-17 default: cancelled by the venue, full refund requested, no notice sent by the system).

// errNeedsBookingsManage aborts the transaction of a closure that asks to cancel bookings without bookings.manage.
var errNeedsBookingsManage = errors.New("httpapi: cancelling bookings needs bookings.manage")

const (
	maxBlackoutReason = 200
	maxBlackoutLength = 90 * 24 * time.Hour
	maxBlackoutAhead  = 365 * 24 * time.Hour
	blackoutGrace     = time.Minute
	maxBlackoutList   = 100
)

func blackoutJSON(id, court string, start, end time.Time, reason string, lifted *time.Time) fiber.Map {
	var l any
	if lifted != nil {
		l = lifted.UTC().Format(time.RFC3339)
	}
	return fiber.Map{"id": id, "court_id": court, "starts_at": start.UTC().Format(time.RFC3339), "ends_at": end.UTC().Format(time.RFC3339), "reason": reason, "lifted_at": l}
}

// blackoutReason trims and bounds a reason; ok is false when it is empty or too long.
func blackoutReason(in *string) (string, bool) {
	if in == nil {
		return "", false
	}
	r := strings.TrimSpace(*in)
	return r, r != "" && utf8.RuneCountInString(r) <= maxBlackoutReason
}

func registerBlackoutRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	add := func(method, path string, guard fiber.Handler, h fiber.Handler) {
		routes[method+" "+path] = true
		if method == http.MethodPost {
			h = idempotent(a, method, path, h)
		}
		app.Add([]string{method}, path, Authenticator(a), guard, h)
	}
	courtGuard := RequireFunctionFor(a, "blackouts.manage", "id", CourtResolver())

	add(http.MethodPost, "/api/v1/courts/:id/blackouts", courtGuard, func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in struct {
			StartsAt *string `json:"starts_at"`
			EndsAt   *string `json:"ends_at"`
			Reason   *string `json:"reason"`
			Cancel   *bool   `json:"cancel_conflicting_bookings"`
		}
		if !decodeBody(c, &in) {
			return nil
		}
		now := a.now()
		parse := func(s *string) (time.Time, bool) {
			if s == nil {
				return time.Time{}, false
			}
			t, err := time.Parse(time.RFC3339, *s)
			return t, err == nil
		}
		start, ok := parse(in.StartsAt)
		if !ok || start.Before(now.Add(-blackoutGrace)) || start.After(now.Add(maxBlackoutAhead)) {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "starts_at", "invalid")
		}
		end, ok := parse(in.EndsAt)
		if !ok || !end.After(start) || end.Sub(start) > maxBlackoutLength {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "ends_at", "invalid")
		}
		reason, ok := blackoutReason(in.Reason)
		if !ok {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "reason", "invalid")
		}
		p, _ := PrincipalOf(c)
		cancel := in.Cancel != nil && *in.Cancel
		var res occupancy.BlackoutResult
		var closure payment.ClosureResult
		var org, venue string
		err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
			bi := occupancy.BlackoutInput{CourtID: c.Params("id"), ActorID: p.UserID, Reason: reason, Start: start, End: end, Now: now}
			if !cancel {
				res, err = occupancy.ApplyBlackout(c.Context(), tx, bi)
				return
			}
			// Cancelling bookings is a second function; the check runs in the same transaction, so a refusal writes nothing.
			if err = tx.QueryRow(c.Context(), `SELECT organization_id::text, venue_id::text FROM courts WHERE id = $1`, c.Params("id")).Scan(&org, &venue); err != nil {
				return err
			}
			ok, err := membership.Can(c.Context(), tx, p.UserID, org, venue, "bookings.manage", now)
			if err != nil {
				return err
			}
			if !ok {
				return errNeedsBookingsManage
			}
			closure, err = payment.CloseCourtCancellingBookings(c.Context(), tx, bi)
			res = closure.Blackout
			return err
		})
		if errors.Is(err, errNeedsBookingsManage) {
			if err := recordDenial(c, a, p.UserID, p.SessionID, org, venue, "bookings.manage"); err != nil {
				return err
			}
			return writeError(c, fiber.StatusForbidden)
		}
		if err != nil {
			return serviceFailure(c, err)
		}
		out := blackoutJSON(res.BlackoutID, c.Params("id"), start, end, reason, nil)
		conflicts := res.ConflictSourceIDs
		out["conflicts_truncated"] = len(conflicts) > maxBlackoutList
		if len(conflicts) > maxBlackoutList {
			conflicts = conflicts[:maxBlackoutList]
		}
		if conflicts == nil {
			conflicts = []string{}
		}
		out["conflicts"] = conflicts
		cancelled, skipped := []fiber.Map{}, []fiber.Map{}
		for _, x := range closure.Cancelled {
			cancelled = append(cancelled, fiber.Map{"booking_id": x.BookingID, "refund_id": x.RefundID, "refund_amount_minor": x.RefundMinor})
		}
		for _, x := range closure.Skipped {
			skipped = append(skipped, fiber.Map{"booking_id": x.BookingID, "reason": x.Reason})
		}
		out["cancelled_bookings"], out["skipped_bookings"] = cancelled, skipped
		return c.Status(fiber.StatusCreated).JSON(out)
	})

	add(http.MethodGet, "/api/v1/courts/:id/blackouts", courtGuard, func(c fiber.Ctx) error {
		items := []fiber.Map{}
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			rows, err := tx.Query(c.Context(), `
SELECT id::text, lower(during), upper(during), reason, lifted_at FROM court_blackouts
WHERE court_id = $1 AND upper(during) > $2 ORDER BY created_at DESC, id LIMIT $3`, c.Params("id"), a.now(), maxBlackoutList)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id, reason string
				var lo, hi time.Time
				var lifted *time.Time
				if err := rows.Scan(&id, &lo, &hi, &reason, &lifted); err != nil {
					return err
				}
				items = append(items, blackoutJSON(id, c.Params("id"), lo, hi, reason, lifted))
			}
			return rows.Err()
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(fiber.Map{"items": items})
	})

	add(http.MethodPost, "/api/v1/blackouts/:id/lift", RequireFunctionFor(a, "blackouts.manage", "id", BlackoutResolver()), func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in struct {
			Reason *string `json:"reason"`
		}
		if !decodeBody(c, &in) {
			return nil
		}
		reason, ok := blackoutReason(in.Reason)
		if !ok {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "reason", "invalid")
		}
		p, _ := PrincipalOf(c)
		var out fiber.Map
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			if err := occupancy.LiftBlackout(c.Context(), tx, p.UserID, c.Params("id"), reason, a.now()); err != nil {
				return err
			}
			var court, why string
			var lo, hi time.Time
			var lifted *time.Time
			if err := tx.QueryRow(c.Context(), `SELECT court_id::text, lower(during), upper(during), reason, lifted_at FROM court_blackouts WHERE id = $1`, c.Params("id")).Scan(&court, &lo, &hi, &why, &lifted); err != nil {
				return err
			}
			out = blackoutJSON(c.Params("id"), court, lo, hi, why, lifted)
			return nil
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(out)
	})
}
