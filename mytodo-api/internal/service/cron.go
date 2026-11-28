package service

import (
	"errors"
	"time"

	"github.com/robfig/cron/v3"
)

// previousOccurrence returns the latest scheduled instant at or before now.
// robfig/cron only exposes Next, so we walk backwards day by day and take the
// last occurrence within the first matching day.
func previousOccurrence(expr string, now time.Time, loc *time.Location) (time.Time, error) {
	sched, err := cron.ParseStandard(expr)
	if err != nil {
		return time.Time{}, err
	}
	if loc == nil {
		loc = now.Location()
	}
	now = now.In(loc)
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	for i := 0; i < 366*8; i++ {
		dayEnd := dayStart.AddDate(0, 0, 1)
		cursor := dayStart.Add(-time.Second)
		var latest time.Time
		for steps := 0; steps < 2000; steps++ {
			next := sched.Next(cursor)
			if next.IsZero() || !next.Before(dayEnd) {
				break
			}
			if !next.After(now) {
				latest = next
			}
			cursor = next
		}
		if !latest.IsZero() {
			return latest, nil
		}
		dayStart = dayStart.AddDate(0, 0, -1)
	}
	return time.Time{}, errors.New("no previous occurrence")
}
