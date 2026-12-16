// Package report answers "what happened at this venue on this date" as a read (slice 12, Troops). Two sections
// are counted on their own days and never forced onto one: money by the day it was posted to the ledger, bookings
// by the day they are played, both in the venue's time zone. A third part lists what is open now.
//
// The money figures are cash movements on the bank_received ledger account, and "booked value" is the price of
// bookings that stand. Neither is revenue: DR-13 and DR-14 have not defined it. The report is computed live in the
// caller's tenant transaction, changes nothing and has no authorization of its own (DR-04).
package report

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/platform/database"
)

// Errors returned by this package.
var (
	ErrInvalidDate   = errors.New("report: date must be a real calendar date YYYY-MM-DD")
	ErrVenueNotFound = errors.New("report: venue not found")
)

// MoneyByCurrency is the cash movement of one currency on the day (amounts in minor units).
type MoneyByCurrency struct {
	Currency       string           `json:"currency"`
	ReceivedMinor  int64            `json:"received_minor"`
	RefundedMinor  int64            `json:"refunded_minor"`
	NetMinor       int64            `json:"net_minor"`
	Receipts       int              `json:"receipts"`
	Refunds        int              `json:"refunds"`
	RefundedByKind map[string]int64 `json:"refunded_by_kind"`
}

// BookedValue is the price of the bookings that stand, in one currency. It is not revenue.
type BookedValue struct {
	Currency    string `json:"currency"`
	AmountMinor int64  `json:"amount_minor"`
}

// BookingDay counts the bookings that start on the day and adds up the booked value per currency.
type BookingDay struct {
	ByStatus    map[string]int `json:"by_status"`
	BookedValue []BookedValue  `json:"booked_value"`
}

// ExceptionOpen is a group of payment exceptions that are still open.
type ExceptionOpen struct {
	Kind        string `json:"kind"`
	Count       int    `json:"count"`
	AmountMinor int64  `json:"amount_minor"`
}

// RefundOpen is a group of refunds that are requested or approved but not completed.
type RefundOpen struct {
	Status      string `json:"status"`
	Count       int    `json:"count"`
	AmountMinor int64  `json:"amount_minor"`
}

// Open is what is outstanding now, whatever the requested date.
type Open struct {
	Exceptions []ExceptionOpen `json:"exceptions"`
	Refunds    []RefundOpen    `json:"refunds"`
}

// Report is the answer for one venue and one venue-local date.
type Report struct {
	VenueID  string            `json:"venue_id"`
	Timezone string            `json:"timezone"`
	Date     string            `json:"date"`
	Money    []MoneyByCurrency `json:"money"`
	Bookings BookingDay        `json:"bookings"`
	Open     Open              `json:"open"`
}

// dayWindow returns [local midnight, next local midnight) of a YYYY-MM-DD date in tz.
func dayWindow(tz *time.Location, date string) (time.Time, time.Time, error) {
	d, err := time.ParseInLocation("2006-01-02", date, tz)
	if err != nil || d.Format("2006-01-02") != date {
		return time.Time{}, time.Time{}, ErrInvalidDate
	}
	return d, time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, tz), nil
}

// DayWindow is dayWindow for other packages: [local midnight, next local midnight) of a YYYY-MM-DD date in tz, or
// ErrInvalidDate.
func DayWindow(tz *time.Location, date string) (time.Time, time.Time, error) {
	return dayWindow(tz, date)
}

// Day builds the report. The date is checked before any database access; a missing venue and a venue hidden by
// row-level security are the same answer.
func Day(ctx context.Context, tx pgx.Tx, venueID, date string) (Report, error) {
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return Report{}, ErrInvalidDate
	}
	if !database.IsUUID(venueID) {
		return Report{}, ErrVenueNotFound
	}
	var tzName string
	if err := tx.QueryRow(ctx, `SELECT timezone FROM venues WHERE id = $1`, venueID).Scan(&tzName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Report{}, ErrVenueNotFound
		}
		return Report{}, err
	}
	tz, err := time.LoadLocation(tzName)
	if err != nil {
		return Report{}, err
	}
	from, to, err := dayWindow(tz, date)
	if err != nil {
		return Report{}, err
	}
	r := Report{VenueID: venueID, Timezone: tzName, Date: date, Money: []MoneyByCurrency{},
		Bookings: BookingDay{ByStatus: map[string]int{}, BookedValue: []BookedValue{}},
		Open:     Open{Exceptions: []ExceptionOpen{}, Refunds: []RefundOpen{}}}
	for _, s := range booking.Statuses() {
		r.Bookings.ByStatus[string(s)] = 0
	}
	if r.Money, err = loadMoney(ctx, tx, venueID, from, to); err != nil {
		return Report{}, err
	}
	if err = loadBookings(ctx, tx, venueID, from, to, &r.Bookings); err != nil {
		return Report{}, err
	}
	if r.Open, err = loadOpen(ctx, tx, venueID); err != nil {
		return Report{}, err
	}
	return r, nil
}
