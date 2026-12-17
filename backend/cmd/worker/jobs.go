package main

import (
	"log/slog"
	"sort"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/jobs"
	"backspin/backend/internal/platform/replay"
)

// buildJobRegistry registers the body of every scheduled job the worker runs. Each job also needs a seeded row of
// scheduled_jobs (a migration); a test keeps the two in step (slice 39).
func buildJobRegistry(db *database.Pool, logger *slog.Logger) (*jobs.Registry, error) {
	reg := jobs.NewRegistry()
	// The expiry sweep frees holds that ran out (ADR-014 item 8, T1-AC-016).
	if err := reg.Register(booking.SweepJobName, booking.SweepJob(db, logger)); err != nil {
		return nil, err
	}
	// Slice 38: stored replay answers older than the window are deleted (hourly).
	if err := reg.Register(replay.ExpireJobName, replay.ExpireJob(db, logger)); err != nil {
		return nil, err
	}
	return reg, nil
}

// diff returns the seeded names that have no registered body and the registered names that have no seeded row.
func diff(seeded, registered []string) (missingBody, missingRow []string) {
	has := func(list []string, n string) bool {
		for _, x := range list {
			if x == n {
				return true
			}
		}
		return false
	}
	for _, n := range seeded {
		if !has(registered, n) {
			missingBody = append(missingBody, n)
		}
	}
	for _, n := range registered {
		if !has(seeded, n) {
			missingRow = append(missingRow, n)
		}
	}
	sort.Strings(missingBody)
	sort.Strings(missingRow)
	return missingBody, missingRow
}
