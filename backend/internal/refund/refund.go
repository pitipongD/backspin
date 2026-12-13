// Package refund calculates what a cancellation refunds. It is pure: the policy snapshot stored on the booking, the
// start time, the cancellation time and the amount paid go in, an amount and an explanation come out (BR-007, T1-AC-019).
// Rounding is half up, provisional until DR-07 is decided. Amounts are satang (THB minor units).
package refund

import (
	"errors"
	"fmt"
	"time"

	"backspin/backend/internal/cancellation"
)

// Initiator says who cancels; BR-007 keeps the customer and venue paths separate.
type Initiator string

// Initiators known to this slice.
const (
	Customer Initiator = "customer"
	Venue    Initiator = "venue"
)

// Errors returned by Calculate.
var (
	ErrNoPolicy         = errors.New("refund: booking has no cancellation policy snapshot")
	ErrInvalidAmount    = errors.New("refund: amount paid must be positive")
	ErrInvalidInitiator = errors.New("refund: unknown initiator")
)

// Result is a refund calculation. Tier names the rule that applied, for example "24h+" or "venue".
type Result struct {
	AmountMinor int64
	Percent     int
	Tier        string
	Explanation string
}

// Calculate applies the policy snapshot to a cancellation made at cancelAt for a booking starting at start.
func Calculate(p *cancellation.Policy, init Initiator, start, cancelAt time.Time, paidMinor int64) (Result, error) {
	if p == nil {
		return Result{}, ErrNoPolicy
	}
	if paidMinor <= 0 {
		return Result{}, ErrInvalidAmount
	}
	var percent int
	var tier string
	hours := wholeHoursBefore(start, cancelAt)
	switch init {
	case Venue:
		percent, tier = p.VenueCancelRefundPercent, "venue"
	case Customer:
		percent, tier = 0, "none"
		for _, t := range p.CustomerTiers {
			if t.MinHoursBefore <= hours {
				percent, tier = t.RefundPercent, fmt.Sprintf("%dh+", t.MinHoursBefore)
				break
			}
		}
	default:
		return Result{}, ErrInvalidInitiator
	}
	amount := halfUpPercent(paidMinor, percent)
	return Result{
		AmountMinor: amount,
		Percent:     percent,
		Tier:        tier,
		Explanation: fmt.Sprintf("Cancellation policy version %d, %s cancellation, %d hours before start, tier %s: %d percent of %s THB paid is %s THB refunded.",
			p.Version, init, max(hours, 0), tier, percent, money(paidMinor), money(amount)),
	}, nil
}

// wholeHoursBefore is the number of complete hours between cancelAt and start, or -1 when cancelAt is after start.
func wholeHoursBefore(start, cancelAt time.Time) int {
	d := start.Sub(cancelAt)
	if d < 0 {
		return -1
	}
	return int(d / time.Hour)
}

// halfUpPercent returns paid * percent / 100 rounded half up without overflowing for large amounts.
func halfUpPercent(paid int64, percent int) int64 {
	whole, rest := paid/100, paid%100
	return whole*int64(percent) + (rest*int64(percent)+50)/100
}

func money(minor int64) string { return fmt.Sprintf("%d.%02d", minor/100, minor%100) }
