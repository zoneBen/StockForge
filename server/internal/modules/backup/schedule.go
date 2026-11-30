package backup

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// DefaultAtTime is used when a policy row has no valid HH:MM value.
const DefaultAtTime = "02:00"

// parseAtTime parses "HH:MM" into hour and minute. The second result is false
// when the value is malformed.
func parseAtTime(raw string) (hour, minute int, ok bool) {
	raw = strings.TrimSpace(raw)
	if len(raw) != 5 || raw[2] != ':' {
		return 0, 0, false
	}
	h, err := strconv.Atoi(raw[:2])
	if err != nil {
		return 0, 0, false
	}
	m, err := strconv.Atoi(raw[3:])
	if err != nil {
		return 0, 0, false
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

// ValidatePolicy checks the values accepted by PUT /system/backups/policies.
func ValidatePolicy(p Policy) error {
	if p.Kind != KindDB && p.Kind != KindFiles {
		return fmt.Errorf("backup: policy kind must be DB or FILES")
	}
	switch p.Schedule {
	case ScheduleHourly, ScheduleDaily, ScheduleWeekly:
	default:
		return fmt.Errorf("backup: invalid schedule %q", p.Schedule)
	}
	if p.IntervalHours < 1 || p.IntervalHours > 8760 {
		return fmt.Errorf("backup: interval_hours must be between 1 and 8760")
	}
	if _, _, ok := parseAtTime(p.AtTime); !ok {
		return fmt.Errorf("backup: at_time must be HH:MM")
	}
	if p.Weekday < 0 || p.Weekday > 6 {
		return fmt.Errorf("backup: weekday must be between 0 and 6")
	}
	if p.RetentionDays < 1 || p.RetentionDays > 3650 {
		return fmt.Errorf("backup: retention_days must be between 1 and 3650")
	}
	return nil
}

// PolicyDueAt reports whether a policy should start a run at now. lastRun is
// the most recent completed run for the same tenant and kind (nil when none).
// Times are interpreted in loc for DAILY and WEEKLY schedules.
func PolicyDueAt(p Policy, lastRun *time.Time, now time.Time, loc *time.Location) bool {
	if !p.Enabled {
		return false
	}
	if loc == nil {
		loc = time.Local
	}
	switch p.Schedule {
	case ScheduleHourly:
		interval := time.Duration(p.IntervalHours) * time.Hour
		if interval <= 0 {
			interval = time.Hour
		}
		if lastRun == nil {
			return true
		}
		return !now.Before(lastRun.Add(interval))
	case ScheduleDaily:
		candidate := dailyCandidate(now.In(loc), p.AtTime, 0)
		if lastRun == nil {
			return !now.Before(candidate)
		}
		return lastRun.Before(candidate) && !now.Before(candidate)
	case ScheduleWeekly:
		candidate := dailyCandidate(now.In(loc), p.AtTime, weeklyOffset(now.In(loc), p.Weekday))
		if lastRun == nil {
			return !now.Before(candidate)
		}
		return lastRun.Before(candidate) && !now.Before(candidate)
	default:
		return false
	}
}

// PolicyNextDue returns the next scheduled time at or after now.
func PolicyNextDue(p Policy, lastRun *time.Time, now time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.Local
	}
	localNow := now.In(loc)
	switch p.Schedule {
	case ScheduleHourly:
		interval := time.Duration(p.IntervalHours) * time.Hour
		if interval <= 0 {
			interval = time.Hour
		}
		if lastRun == nil {
			return now
		}
		next := lastRun.Add(interval)
		if next.Before(now) {
			return now
		}
		return next
	case ScheduleDaily:
		candidate := dailyCandidate(localNow, p.AtTime, 0)
		if candidate.Before(now) {
			candidate = candidate.Add(24 * time.Hour)
		}
		if lastRun != nil && !lastRun.Before(candidate) {
			candidate = candidate.Add(24 * time.Hour)
		}
		return candidate
	case ScheduleWeekly:
		offset := weeklyOffset(localNow, p.Weekday)
		candidate := dailyCandidate(localNow, p.AtTime, offset)
		if candidate.Before(now) {
			candidate = candidate.Add(7 * 24 * time.Hour)
		}
		if lastRun != nil && !lastRun.Before(candidate) {
			candidate = candidate.Add(7 * 24 * time.Hour)
		}
		return candidate
	default:
		return now
	}
}

func dailyCandidate(localNow time.Time, atTime string, daysBack int) time.Time {
	hour, minute, ok := parseAtTime(atTime)
	if !ok {
		hour, minute, _ = parseAtTime(DefaultAtTime)
	}
	y, m, d := localNow.Date()
	return time.Date(y, m, d-daysBack, hour, minute, 0, 0, localNow.Location())
}

func weeklyOffset(localNow time.Time, weekday int) int {
	return (int(localNow.Weekday()) - weekday + 7) % 7
}
