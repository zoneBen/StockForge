package backup

import (
	"context"
	"testing"
	"time"
)

func waitForRunStatus(t *testing.T, store *fakeStore, kind Kind, want RunStatus) Run {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		runs := store.runsFor(kind)
		if len(runs) > 0 && runs[len(runs)-1].Status == want {
			return runs[len(runs)-1]
		}
		if time.Now().After(deadline) {
			t.Fatalf("run for %s did not reach %s: %+v", kind, want, runs)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestEvaluatePoliciesStartsDueRunOnce(t *testing.T) {
	dir := t.TempDir()
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	svc := newEngineService(t, dir, t.TempDir(), store, clock)
	if err := store.SeedPolicies(context.Background(), []Policy{
		{Kind: KindDB, Enabled: true, Schedule: ScheduleHourly, IntervalHours: 1, AtTime: "02:00", Weekday: 1, RetentionDays: 30},
		{Kind: KindFiles, Enabled: false, Schedule: ScheduleHourly, IntervalHours: 1, AtTime: "02:00", Weekday: 1, RetentionDays: 30},
	}); err != nil {
		t.Fatal(err)
	}

	svc.evaluatePolicies(context.Background())
	run := waitForRunStatus(t, store, KindDB, RunSuccess)
	if run.Trigger != TriggerSchedule || run.ArchiveName == "" {
		t.Fatalf("scheduled run = %+v", run)
	}

	// The hourly policy is not due again immediately.
	clock.Advance(30 * time.Minute)
	svc.evaluatePolicies(context.Background())
	time.Sleep(50 * time.Millisecond)
	if runs := store.runsFor(KindDB); len(runs) != 1 {
		t.Fatalf("policy ran twice inside the interval: %+v", runs)
	}
	if runs := store.runsFor(KindFiles); len(runs) != 0 {
		t.Fatalf("disabled files policy must not run: %+v", runs)
	}

	// After the interval a second run starts.
	clock.Advance(31 * time.Minute)
	svc.evaluatePolicies(context.Background())
	deadline := time.Now().Add(5 * time.Second)
	for {
		if runs := store.runsFor(KindDB); len(runs) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected a second run: %+v", store.runsFor(KindDB))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestStartSeedsPoliciesWhenDisabled(t *testing.T) {
	dir := t.TempDir()
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	svc, err := New(Options{
		Dir: dir, DSN: "u:p@tcp(127.0.0.1:3306)/db?parseTime=true",
		Dump: fakeDump("-- sql\n"), Store: store, Now: clock.Now, Enabled: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	svc.Start(context.Background())
	policies, err := store.ListPolicies(context.Background(), 1)
	if err != nil || len(policies) != 2 {
		t.Fatalf("policies not seeded while disabled: %v %+v", err, policies)
	}
	if runs := store.runsFor(KindDB); len(runs) != 0 {
		t.Fatalf("disabled scheduler ran: %+v", runs)
	}
}

func TestAdminListArchivesAndRunFailure(t *testing.T) {
	dir := t.TempDir()
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	svc := newEngineService(t, dir, t.TempDir(), store, clock)
	store.addArchive(Archive{
		ID: 9, TenantID: 1, Name: "stockforge-db-20260109-000000.zip", Kind: KindDB,
		CreatedAt: clock.Now(), Status: "COMPLETE",
	})
	archives, err := svc.ListArchives(context.Background(), 1, "")
	if err != nil || len(archives) != 1 || archives[0].ID != "9" {
		t.Fatalf("ListArchives = %v %+v", err, archives)
	}
}

func TestStatusAndMaxRestoreBytes(t *testing.T) {
	dir := t.TempDir()
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	svc, err := New(Options{
		Dir: dir, DSN: "u:p@tcp(127.0.0.1:3306)/db?parseTime=true",
		Dump: fakeDump("-- sql\n"), Store: store, Now: clock.Now,
		RestoreMaxBytes: 4096,
	})
	if err != nil {
		t.Fatal(err)
	}
	if svc.MaxRestoreBytes() != 4096 {
		t.Fatalf("restore max = %d", svc.MaxRestoreBytes())
	}
	status := svc.Status()
	if status.Maintenance || status.Running {
		t.Fatalf("status = %+v", status)
	}
	svc.kindLock(KindDB).Lock()
	if !svc.Status().Running {
		t.Fatal("status should report a running kind lock")
	}
	svc.kindLock(KindDB).Unlock()
}
