package membership

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"backspin/backend/internal/audit"
	"backspin/backend/internal/platform/database"
)

// ErrTooManyOrganizations: the user already owns the allowed number of organizations (slice 44).
var ErrTooManyOrganizations = errors.New("membership: too many organizations")

// MaxNameLength is the longest legal or display name, in characters, after trimming.
const MaxNameLength = 200

// Created is what CreateOrganization made.
type Created struct{ OrganizationID, MembershipID string }

// CreateOrganization makes an organization and its first and only owner, the user (T1-REQ-002, slice 44), through
// app.create_organization (migration 0028): the runtime role has no INSERT on organizations, so this is the only
// path. tx is a transaction of that user; no organization context is needed, because none exists yet. userID must be
// the authenticated user: the function takes it as a parameter and does not check who is calling. The two audit
// events are written in the same transaction, so an organization without its events cannot exist.
func CreateOrganization(ctx context.Context, tx pgx.Tx, userID, legalName, displayName string, maxOwned int, now time.Time) (Created, error) {
	var c Created
	legalName, displayName = strings.TrimSpace(legalName), strings.TrimSpace(displayName)
	for _, n := range []string{legalName, displayName} {
		if n == "" || utf8.RuneCountInString(n) > MaxNameLength {
			return c, ErrInvalid
		}
	}
	if !database.IsUUID(userID) || maxOwned < 1 {
		return c, ErrInvalid
	}
	err := tx.QueryRow(ctx, `SELECT organization_id::text, membership_id::text FROM app.create_organization($1, $2, $3, $4)`,
		userID, legalName, displayName, maxOwned).Scan(&c.OrganizationID, &c.MembershipID)
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) {
			switch {
			case pg.Code == "P0001" && pg.Message == "organization_limit_reached":
				return Created{}, ErrTooManyOrganizations
			case pg.Code == "22023":
				return Created{}, ErrInvalid
			}
		}
		return Created{}, err
	}
	if err := widenToOrganization(ctx, tx, c.OrganizationID); err != nil {
		return Created{}, err
	}
	if err := audit.Record(ctx, tx, audit.Event{OrganizationID: c.OrganizationID, ActorID: userID, Action: audit.OrganizationCreate,
		TargetType: "organization", TargetID: c.OrganizationID, Reason: "organization created", At: now,
		Detail: map[string]any{"legal_name": legalName, "display_name": displayName}}); err != nil {
		return Created{}, err
	}
	if err := audit.Record(ctx, tx, audit.Event{OrganizationID: c.OrganizationID, ActorID: userID, Action: audit.MembershipGrant,
		TargetType: "membership", TargetID: c.MembershipID, Reason: "first owner of a new organization", At: now,
		Detail: map[string]any{"user_id": userID, "role": RoleOwner, "venue_id": "", "functions": []string{}}}); err != nil {
		return Created{}, err
	}
	return c, nil
}

// widenToOrganization adds the new organization to this transaction's organization context, and nothing else. It
// exists only because the organization did not exist when the transaction began, so the audit inserts (which row-level
// security allows only for organizations in the context) could not otherwise be written in the same transaction.
func widenToOrganization(ctx context.Context, tx pgx.Tx, organizationID string) error {
	_, err := tx.Exec(ctx, `SELECT set_config('app.org_ids', '{' || array_to_string(app.current_org_ids() || ARRAY[$1::uuid], ',') || '}', true)`, organizationID)
	return err
}
