package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/court"
)

// Court setup routes (slice 27): create and edit a court and change its status (function courts.manage). Each is
// Authenticator, then the resource-scoped guard, then a thin handler: validate the body, run one tenant transaction,
// answer with the court. Archiving is not offered here (see court.ChangeStatus).

const (
	maxCourtName    = 120
	maxCourtSurface = 60
	maxCourtCap     = 100
	maxHoursWindows = 28
)

type courtIn struct {
	Name     *string `json:"name"`
	Surface  *string `json:"surface"`
	Capacity *int    `json:"capacity"`
}

// invalid answers 422 for the first bad field; it reports false when the body is acceptable.
func (in courtIn) invalid(c fiber.Ctx, nameRequired bool) bool {
	switch {
	case in.Name == nil && nameRequired, in.Name != nil && (strings.TrimSpace(*in.Name) == "" || utf8.RuneCountInString(*in.Name) > maxCourtName):
		_ = writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "name", "invalid")
	case in.Surface != nil && utf8.RuneCountInString(*in.Surface) > maxCourtSurface:
		_ = writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "surface", "invalid")
	case in.Capacity != nil && (*in.Capacity < 1 || *in.Capacity > maxCourtCap):
		_ = writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "capacity", "invalid")
	default:
		return false
	}
	return true
}

func courtJSON(v court.CourtView) fiber.Map {
	return fiber.Map{"id": v.ID, "venue_id": v.VenueID, "name": v.Name, "surface": v.Surface, "capacity": v.Capacity, "status": string(v.Status)}
}

func registerCourtSetupRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	add := func(method, path string, guard fiber.Handler, h fiber.Handler) {
		routes[method+" "+path] = true
		if method == http.MethodPost || method == http.MethodPatch || method == http.MethodPut {
			h = idempotent(a, method, path, h)
		}
		app.Add([]string{method}, path, Authenticator(a), guard, h)
	}
	venueGuard := RequireFunctionFor(a, "courts.manage", "id", VenueResolver())
	courtGuard := RequireFunctionFor(a, "courts.manage", "id", CourtResolver())

	add(http.MethodPost, "/api/v1/venues/:id/courts", venueGuard, func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in courtIn
		if !decodeBody(c, &in) || in.invalid(c, true) {
			return nil
		}
		p, _ := PrincipalOf(c)
		var out court.CourtView
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			var org string
			if err := tx.QueryRow(c.Context(), `SELECT organization_id::text FROM venues WHERE id = $1`, c.Params("id")).Scan(&org); err != nil {
				return court.ErrNotFound
			}
			n := court.NewCourt{VenueID: c.Params("id"), OrganizationID: org, Name: strings.TrimSpace(*in.Name)}
			if in.Surface != nil {
				n.Surface = *in.Surface
			}
			if in.Capacity != nil {
				n.Capacity = *in.Capacity
			}
			created, err := court.Create(c.Context(), tx, p.UserID, n)
			if err != nil {
				return err
			}
			out, err = court.Load(c.Context(), tx, created.ID)
			return err
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.Status(fiber.StatusCreated).JSON(courtJSON(out))
	})

	add(http.MethodPatch, "/api/v1/courts/:id", courtGuard, func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in courtIn
		if !decodeBody(c, &in) {
			return nil
		}
		if in.Name == nil && in.Surface == nil && in.Capacity == nil {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "request", "empty")
		}
		if in.invalid(c, false) {
			return nil
		}
		if in.Name != nil {
			trimmed := strings.TrimSpace(*in.Name)
			in.Name = &trimmed
		}
		p, _ := PrincipalOf(c)
		var out court.CourtView
		err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
			out, err = court.Edit(c.Context(), tx, p.UserID, c.Params("id"), court.CourtEdit{Name: in.Name, Surface: in.Surface, Capacity: in.Capacity})
			return
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(courtJSON(out))
	})

	add(http.MethodPost, "/api/v1/courts/:id/status", courtGuard, func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in struct {
			Status string `json:"status"`
		}
		if !decodeBody(c, &in) {
			return nil
		}
		to := court.CourtStatus(in.Status)
		if to != court.StatusActive && to != court.StatusMaintenance && to != court.StatusSuspended {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "status", "invalid")
		}
		p, _ := PrincipalOf(c)
		var out court.CourtView
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			if err := court.ChangeStatus(c.Context(), tx, p.UserID, c.Params("id"), to, a.now()); err != nil {
				return err
			}
			var err error
			out, err = court.Load(c.Context(), tx, c.Params("id"))
			return err
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(courtJSON(out))
	})

	add(http.MethodPut, "/api/v1/courts/:id/operating-hours", RequireFunctionFor(a, "hours.manage", "id", CourtResolver()), func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in struct {
			Windows []struct {
				Weekday int    `json:"weekday"`
				Open    string `json:"open"`
				Close   string `json:"close"`
			} `json:"windows"`
			EffectiveFrom *string `json:"effective_from"`
		}
		if !decodeBody(c, &in) {
			return nil
		}
		ws := make([]court.Window, 0, len(in.Windows))
		for _, w := range in.Windows {
			ws = append(ws, court.Window{Weekday: w.Weekday, Open: w.Open, Close: w.Close})
		}
		if len(ws) == 0 || len(ws) > maxHoursWindows || court.ValidateWindows(ws) != nil {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "windows", "invalid")
		}
		var from *time.Time
		if in.EffectiveFrom != nil {
			d, err := time.Parse("2006-01-02", *in.EffectiveFrom)
			if err != nil {
				return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "effective_from", "invalid")
			}
			from = &d
		}
		p, _ := PrincipalOf(c)
		var date time.Time
		err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
			date, err = court.ChangeHours(c.Context(), tx, p.UserID, c.Params("id"), ws, from, a.now())
			return
		})
		if errors.Is(err, court.ErrInvalidWindows) {
			// the windows passed ValidateWindows above, so what the service refused is the date
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "effective_from", "invalid")
		}
		if err != nil {
			return serviceFailure(c, err)
		}
		out := make([]fiber.Map, 0, len(ws))
		for _, w := range ws {
			out = append(out, fiber.Map{"weekday": w.Weekday, "open": w.Open, "close": w.Close})
		}
		return c.JSON(fiber.Map{"court_id": c.Params("id"), "effective_from": date.Format("2006-01-02"), "windows": out})
	})
}
