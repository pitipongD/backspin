package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"time"

	"github.com/gofiber/fiber/v3"

	"backspin/backend/internal/identity"
)

const maxAuthBody = 8 << 10

// decodeBody reads one JSON object with no unknown fields and nothing after it. On failure it has already written
// the 400, and never echoes the body.
func decodeBody(c fiber.Ctx, out any) bool {
	raw := c.Body()
	if len(raw) == 0 || len(raw) > maxAuthBody {
		_ = writeError(c, fiber.StatusBadRequest)
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		_ = writeError(c, fiber.StatusBadRequest)
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		_ = writeError(c, fiber.StatusBadRequest)
		return false
	}
	return true
}

func writeFieldError(c fiber.Ctx, field, code string) error {
	return writeFieldErrorStatus(c, fiber.StatusBadRequest, field, code)
}

func writeFieldErrorStatus(c fiber.Ctx, status int, field, code string) error {
	ec, msg := statusCode(status)
	return c.Status(status).JSON(ErrorBody{Error: ErrorDetail{
		Code: ec, Message: msg,
		FieldErrors: []FieldError{{Field: field, Code: code}}, CorrelationID: CorrelationID(c),
	}})
}

// sourceLabel is the coarse throttle source: the peer address truncated to /24 (IPv4) or /48 (IPv6). Proxy headers
// are never read.
func sourceLabel(c fiber.Ctx) string {
	addr, ok := netip.AddrFromSlice(c.RequestCtx().RemoteIP())
	if !ok {
		return "unknown"
	}
	addr = addr.Unmap()
	bits := 48
	if addr.Is4() {
		bits = 24
	}
	p, err := addr.Prefix(bits)
	if err != nil {
		return "unknown"
	}
	return p.String()
}

func credentialsJSON(cr identity.Credentials) fiber.Map {
	return fiber.Map{
		"access": cr.Access, "refresh": cr.Refresh,
		"access_expires_at":  cr.AccessExpiresAt.UTC().Format(time.RFC3339),
		"refresh_expires_at": cr.RefreshExpiresAt.UTC().Format(time.RFC3339),
	}
}

// identityFailure maps a service error to the generic responses. Anything unexpected becomes the 500 path.
func identityFailure(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, identity.ErrInvalidCredentials), errors.Is(err, identity.ErrInvalidSession):
		return writeError(c, fiber.StatusUnauthorized)
	case errors.Is(err, identity.ErrThrottled):
		return writeError(c, fiber.StatusTooManyRequests)
	}
	return err
}

func registerAuthRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	add := func(method, path string, h ...fiber.Handler) {
		routes[method+" "+path] = true
		rest := make([]any, 0, len(h)-1)
		for _, x := range h[1:] {
			rest = append(rest, x)
		}
		app.Add([]string{method}, path, h[0], rest...)
	}
	if a.Channel != nil {
		add("POST", "/api/v1/auth/register", func(c fiber.Ctx) error {
			var in struct{ Identifier, Password string }
			if !decodeBody(c, &in) {
				return nil
			}
			err := identity.StartRegistration(c.Context(), a.Pool, a.Channel, a.Identity, a.now(), in.Identifier, in.Password)
			switch {
			case errors.Is(err, identity.ErrInvalidIdentifier):
				return writeFieldError(c, "identifier", "invalid")
			case errors.Is(err, identity.ErrWeakPassword):
				return writeFieldError(c, "password", "weak")
			case errors.Is(err, identity.ErrThrottled):
				return writeError(c, fiber.StatusTooManyRequests)
			case err != nil:
				return err
			}
			return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"status": "accepted"})
		})
		add("POST", "/api/v1/auth/register/verify", func(c fiber.Ctx) error {
			var in struct{ Identifier, Code string }
			if !decodeBody(c, &in) {
				return nil
			}
			id, err := identity.CompleteRegistration(c.Context(), a.Pool, a.Identity, a.now(), in.Identifier, in.Code)
			switch {
			case errors.Is(err, identity.ErrInvalidCode), errors.Is(err, identity.ErrInvalidIdentifier):
				return writeFieldError(c, "code", "invalid")
			case errors.Is(err, identity.ErrThrottled):
				return writeError(c, fiber.StatusTooManyRequests)
			case err != nil:
				return err
			}
			return c.Status(fiber.StatusCreated).JSON(fiber.Map{"user_id": id})
		})
	}
	add("POST", "/api/v1/auth/sign-in", func(c fiber.Ctx) error {
		var in struct{ Identifier, Password, Device string }
		if !decodeBody(c, &in) {
			return nil
		}
		cr, err := identity.SignIn(c.Context(), a.Pool, a.Identity, a.now(), in.Identifier, in.Password, sourceLabel(c), in.Device)
		if err != nil {
			return identityFailure(c, err)
		}
		return c.JSON(credentialsJSON(cr))
	})
	add("POST", "/api/v1/auth/refresh", func(c fiber.Ctx) error {
		var in struct{ Refresh string }
		if !decodeBody(c, &in) {
			return nil
		}
		cr, err := identity.Refresh(c.Context(), a.Pool, a.Identity, a.now(), in.Refresh)
		if err != nil {
			return identityFailure(c, err)
		}
		return c.JSON(credentialsJSON(cr))
	})
	add("POST", "/api/v1/auth/sign-out", Authenticator(a), func(c fiber.Ctx) error {
		p, _ := PrincipalOf(c)
		if err := identity.SignOut(c.Context(), a.Pool, a.now(), p.SessionID); err != nil {
			return err
		}
		return c.SendStatus(fiber.StatusNoContent)
	})
}
