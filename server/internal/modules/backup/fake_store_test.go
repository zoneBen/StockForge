package backup

import (
	"context"
	"sort"
	"sync"
	"time"
)

// fakeStore is an in-memory Store for unit tests.
type fakeStore struct {
	mu       sync.Mutex
	tenants  []int64
	policies map[int64]map[Kind]Policy
	archives []Archive
	runs     []Run
	locks    map[string]bool
}

func newFakeStore(tenants ...int64) *fakeStore {
	return &fakeStore{
		tenants:  tenants,
		policies: make(map[int64]map[Kind]Policy),
		locks:    make(map[string]bool),
	}
}

func (f *fakeStore) SeedPolicies(_ context.Context, defaults []Policy) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, tenantID := range f.tenants {
		if f.policies[tenantID] == nil {
			f.policies[tenantID] = make(map[Kind]Policy)
		}
		for _, def := range defaults {
			if _, ok := f.policies[tenantID][def.Kind]; ok {
				continue
			}
			def.TenantID = tenantID
			def.UpdatedAt = time.Now()
			f.policies[tenantID][def.Kind] = def
		}
	}
	return nil
}

func (f *fakeStore) TenantIDs(context.Context) ([]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int64(nil), f.tenants...), nil
}

func (f *fakeStore) ListPolicies(_ context.Context, tenantID int64) ([]Policy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Policy
	for _, p := range f.policies[tenantID] {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out, nil
}

func (f *fakeStore) GetPolicy(_ context.Context, tenantID int64, kind Kind) (*Policy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.policies[tenantID][kind]
	if !ok {
		return nil, nil
	}
	return &p, nil
}

func (f *fakeStore) UpdatePolicy(_ context.Context, p Policy) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.policies[p.TenantID] == nil {
		f.policies[p.TenantID] = make(map[Kind]Policy)
	}
	p.UpdatedAt = time.Now()
	f.policies[p.TenantID][p.Kind] = p
	return nil
}

func (f *fakeStore) InsertArchive(_ context.Context, a *Archive) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.archives = append(f.archives, *a)
	return nil
}

func (f *fakeStore) UpdateArchiveVerified(_ context.Context, id int64, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.archives {
		if f.archives[i].ID == id {
			v := at
			f.archives[i].LastVerifiedAt = &v
		}
	}
	return nil
}

func (f *fakeStore) LatestCompleteArchive(_ context.Context, tenantID int64, kind Kind) (*Archive, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var best *Archive
	for i := range f.archives {
		a := f.archives[i]
		if a.TenantID != tenantID || a.Kind != kind || a.Status != "COMPLETE" {
			continue
		}
		if best == nil || a.CreatedAt.After(best.CreatedAt) || (a.CreatedAt.Equal(best.CreatedAt) && a.ID > best.ID) {
			copy := a
			best = &copy
		}
	}
	return best, nil
}

func (f *fakeStore) ListArchives(_ context.Context, tenantID int64, kind Kind) ([]Archive, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Archive
	for _, a := range f.archives {
		if a.TenantID == tenantID && a.Kind == kind {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (f *fakeStore) DeleteArchive(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.archives {
		if f.archives[i].ID == id {
			f.archives = append(f.archives[:i], f.archives[i+1:]...)
			return nil
		}
	}
	return nil
}

func (f *fakeStore) InsertRun(_ context.Context, r *Run) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.runs = append(f.runs, *r)
	return nil
}

func (f *fakeStore) FinishRun(_ context.Context, r *Run) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.runs {
		if f.runs[i].ID == r.ID {
			f.runs[i] = *r
			return nil
		}
	}
	f.runs = append(f.runs, *r)
	return nil
}

func (f *fakeStore) RecentRuns(_ context.Context, tenantID int64, limit int) ([]Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Run
	for _, r := range f.runs {
		if r.TenantID == tenantID {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.After(out[j].StartedAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) LastRun(_ context.Context, tenantID int64, kind Kind) (*Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var best *Run
	for i := range f.runs {
		r := f.runs[i]
		if r.TenantID != tenantID || r.Kind != kind || r.Status == RunRunning {
			continue
		}
		if best == nil || r.StartedAt.After(best.StartedAt) {
			copy := r
			best = &copy
		}
	}
	return best, nil
}

func (f *fakeStore) AcquireLock(_ context.Context, key string) (func(), bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.locks[key] {
		return nil, false, nil
	}
	f.locks[key] = true
	return func() {
		f.mu.Lock()
		delete(f.locks, key)
		f.mu.Unlock()
	}, true, nil
}

func (f *fakeStore) archiveCount(kind Kind) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, a := range f.archives {
		if a.Kind == kind {
			n++
		}
	}
	return n
}

func (f *fakeStore) runsFor(kind Kind) []Run {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Run
	for _, r := range f.runs {
		if r.Kind == kind {
			out = append(out, r)
		}
	}
	return out
}

func (f *fakeStore) addArchive(a Archive) {
	f.mu.Lock()
	f.archives = append(f.archives, a)
	f.mu.Unlock()
}

// testClock is a mutable clock for deterministic archive names.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func newTestClock(t time.Time) *testClock { return &testClock{t: t} }

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) Set(t time.Time) {
	c.mu.Lock()
	c.t = t
	c.mu.Unlock()
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}
