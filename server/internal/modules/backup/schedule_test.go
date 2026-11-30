package backup

import (
	"testing"
	"time"
)

func ptrTime(t time.Time) *time.Time { return &t }

func TestPolicyDueAtHourly(t *testing.T) {
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	p := Policy{Enabled: true, Kind: KindDB, Schedule: ScheduleHourly, IntervalHours: 2, AtTime: "02:00", RetentionDays: 30}

	if !PolicyDueAt(p, nil, now, time.UTC) {
		t.Fatal("no previous run should be due")
	}
	if PolicyDueAt(p, ptrTime(now.Add(-time.Hour)), now, time.UTC) {
		t.Fatal("1h old with a 2h interval must not be due")
	}
	if !PolicyDueAt(p, ptrTime(now.Add(-121*time.Minute)), now, time.UTC) {
		t.Fatal("2h+ old must be due")
	}
	disabled := p
	disabled.Enabled = false
	if PolicyDueAt(disabled, nil, now, time.UTC) {
		t.Fatal("disabled policy must never be due")
	}
}

func TestPolicyDueAtDaily(t *testing.T) {
	p := Policy{Enabled: true, Kind: KindDB, Schedule: ScheduleDaily, AtTime: "02:00", RetentionDays: 30}
	morning := time.Date(2026, 1, 10, 1, 0, 0, 0, time.UTC)
	after := time.Date(2026, 1, 10, 3, 0, 0, 0, time.UTC)
	yesterday := time.Date(2026, 1, 9, 3, 0, 0, 0, time.UTC)
	todayRun := time.Date(2026, 1, 10, 2, 30, 0, 0, time.UTC)

	if PolicyDueAt(p, nil, morning, time.UTC) {
		t.Fatal("before at_time with no previous run must wait")
	}
	if !PolicyDueAt(p, nil, after, time.UTC) {
		t.Fatal("after at_time with no previous run must run")
	}
	if !PolicyDueAt(p, ptrTime(yesterday), after, time.UTC) {
		t.Fatal("yesterday's run must not satisfy today's schedule")
	}
	if PolicyDueAt(p, ptrTime(todayRun), after, time.UTC) {
		t.Fatal("already ran after today's at_time")
	}
}

func TestPolicyDueAtWeekly(t *testing.T) {
	// 2026-01-05 is a Monday.
	p := Policy{Enabled: true, Kind: KindFiles, Schedule: ScheduleWeekly, AtTime: "02:00", Weekday: 1, RetentionDays: 30}
	mondayEarly := time.Date(2026, 1, 5, 1, 0, 0, 0, time.UTC)
	mondayAfter := time.Date(2026, 1, 5, 3, 0, 0, 0, time.UTC)
	prevMonday := time.Date(2025, 12, 29, 3, 0, 0, 0, time.UTC)
	thisMonday := time.Date(2026, 1, 5, 2, 30, 0, 0, time.UTC)

	if PolicyDueAt(p, nil, mondayEarly, time.UTC) {
		t.Fatal("before weekly time must wait")
	}
	if !PolicyDueAt(p, ptrTime(prevMonday), mondayAfter, time.UTC) {
		t.Fatal("previous week's run must not satisfy this week")
	}
	if PolicyDueAt(p, ptrTime(thisMonday), mondayAfter, time.UTC) {
		t.Fatal("already ran this week")
	}

	// Tuesday after a missed Monday run is still due.
	tuesday := time.Date(2026, 1, 6, 10, 0, 0, 0, time.UTC)
	if !PolicyDueAt(p, ptrTime(prevMonday), tuesday, time.UTC) {
		t.Fatal("missed weekly run should catch up")
	}
}

func TestPolicyNextDue(t *testing.T) {
	p := Policy{Enabled: true, Kind: KindDB, Schedule: ScheduleDaily, AtTime: "02:00", RetentionDays: 30}
	now := time.Date(2026, 1, 10, 1, 0, 0, 0, time.UTC)
	next := PolicyNextDue(p, nil, now, time.UTC)
	if !next.Equal(time.Date(2026, 1, 10, 2, 0, 0, 0, time.UTC)) {
		t.Fatalf("next = %v", next)
	}
	now = time.Date(2026, 1, 10, 3, 0, 0, 0, time.UTC)
	next = PolicyNextDue(p, ptrTime(time.Date(2026, 1, 10, 2, 30, 0, 0, time.UTC)), now, time.UTC)
	if !next.Equal(time.Date(2026, 1, 11, 2, 0, 0, 0, time.UTC)) {
		t.Fatalf("next after today's run = %v", next)
	}
}

func TestValidatePolicy(t *testing.T) {
	valid := Policy{Kind: KindDB, Schedule: ScheduleDaily, IntervalHours: 24, AtTime: "02:00", Weekday: 1, RetentionDays: 30}
	if err := ValidatePolicy(valid); err != nil {
		t.Fatalf("valid policy: %v", err)
	}
	cases := []Policy{
		{Kind: KindBoth, Schedule: ScheduleDaily, IntervalHours: 24, AtTime: "02:00", Weekday: 1, RetentionDays: 30},
		{Kind: KindDB, Schedule: "YEARLY", IntervalHours: 24, AtTime: "02:00", Weekday: 1, RetentionDays: 30},
		{Kind: KindDB, Schedule: ScheduleDaily, IntervalHours: 0, AtTime: "02:00", Weekday: 1, RetentionDays: 30},
		{Kind: KindDB, Schedule: ScheduleDaily, IntervalHours: 24, AtTime: "25:00", Weekday: 1, RetentionDays: 30},
		{Kind: KindDB, Schedule: ScheduleWeekly, IntervalHours: 24, AtTime: "02:00", Weekday: 7, RetentionDays: 30},
		{Kind: KindDB, Schedule: ScheduleDaily, IntervalHours: 24, AtTime: "02:00", Weekday: 1, RetentionDays: 0},
	}
	for _, c := range cases {
		if err := ValidatePolicy(c); err == nil {
			t.Errorf("expected invalid policy: %+v", c)
		}
	}
}
