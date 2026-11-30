package notify

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
)

var testNow = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

type fakeRepo struct {
	mu      sync.Mutex
	tenants []int64
	audit   map[int64][]AuditRow
	cursors map[int64]int64
	rules   map[int64]map[string]Rule

	events      []*EventRecord
	eventsByID  map[int64]*EventRecord
	eventsAudit map[int64]map[int64]*EventRecord
	nextEventID int64

	notifications []*Notification
	recipients    map[int64][]int64
	read          map[int64]map[int64]bool
	statuses      map[int64]map[int64]map[string]DeliveryStatus

	activeAll map[int64][]int64
	active    map[int64]map[int64]bool

	channels []ChannelConfig

	failEnsureAuditID int64
	failBroadcast     bool
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		audit:       map[int64][]AuditRow{},
		cursors:     map[int64]int64{},
		rules:       map[int64]map[string]Rule{},
		eventsByID:  map[int64]*EventRecord{},
		eventsAudit: map[int64]map[int64]*EventRecord{},
		recipients:  map[int64][]int64{},
		read:        map[int64]map[int64]bool{},
		statuses:    map[int64]map[int64]map[string]DeliveryStatus{},
		activeAll:   map[int64][]int64{},
		active:      map[int64]map[int64]bool{},
	}
}

func (f *fakeRepo) TenantsWithAudit(context.Context) ([]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int64(nil), f.tenants...), nil
}

func (f *fakeRepo) AuditCursor(_ context.Context, tenantID int64) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cursors[tenantID], nil
}

func (f *fakeRepo) SetAuditCursor(_ context.Context, tenantID, auditID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cursors[tenantID] = auditID
	return nil
}

func (f *fakeRepo) NextAuditBatch(_ context.Context, tenantID, afterID int64, limit int) ([]AuditRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []AuditRow
	for _, row := range f.audit[tenantID] {
		if row.ID <= afterID {
			continue
		}
		out = append(out, row)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (f *fakeRepo) ListRules(_ context.Context, tenantID int64) (map[string]Rule, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]Rule{}
	for key, rule := range f.rules[tenantID] {
		out[key] = rule
	}
	return out, nil
}

func (f *fakeRepo) GetRule(_ context.Context, tenantID int64, key string) (*Rule, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rule, ok := f.rules[tenantID][key]
	if !ok {
		return nil, nil
	}
	return &rule, nil
}

func (f *fakeRepo) UpsertRule(_ context.Context, rule Rule) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rules[rule.TenantID] == nil {
		f.rules[rule.TenantID] = map[string]Rule{}
	}
	f.rules[rule.TenantID][rule.EventKey] = rule
	return nil
}

func (f *fakeRepo) EnsureRules(_ context.Context, rules []Rule) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, rule := range rules {
		if f.rules[rule.TenantID] == nil {
			f.rules[rule.TenantID] = map[string]Rule{}
		}
		if _, ok := f.rules[rule.TenantID][rule.EventKey]; !ok {
			f.rules[rule.TenantID][rule.EventKey] = rule
		}
	}
	return nil
}

func (f *fakeRepo) EnsureEvent(_ context.Context, ev *EventRecord) (*EventRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failEnsureAuditID > 0 && ev.SourceAuditID == f.failEnsureAuditID {
		return nil, errors.New("ensure event failed")
	}
	if f.eventsAudit[ev.TenantID] == nil {
		f.eventsAudit[ev.TenantID] = map[int64]*EventRecord{}
	}
	if existing, ok := f.eventsAudit[ev.TenantID][ev.SourceAuditID]; ok {
		copied := *existing
		return &copied, nil
	}
	f.nextEventID++
	ev.ID = 1000 + f.nextEventID
	stored := *ev
	f.events = append(f.events, &stored)
	f.eventsByID[stored.ID] = &stored
	f.eventsAudit[ev.TenantID][ev.SourceAuditID] = &stored
	copied := stored
	return &copied, nil
}

func (f *fakeRepo) MarkEventProcessed(_ context.Context, tenantID, eventID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ev, ok := f.eventsByID[eventID]; ok && ev.TenantID == tenantID && ev.ProcessedAt == nil {
		t := testNow
		ev.ProcessedAt = &t
	}
	return nil
}

func (f *fakeRepo) CommitBroadcast(_ context.Context, n *Notification, userIDs []int64, eventID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failBroadcast {
		return errors.New("broadcast failed")
	}
	if eventID > 0 {
		ev, ok := f.eventsByID[eventID]
		if !ok {
			return fmt.Errorf("event %d not found", eventID)
		}
		if ev.ProcessedAt != nil {
			return ErrAlreadyProcessed
		}
		t := testNow
		ev.ProcessedAt = &t
	}
	if n.ID == 0 {
		n.ID = 9000 + int64(len(f.notifications)+1)
	}
	stored := *n
	f.notifications = append(f.notifications, &stored)
	f.recipients[n.ID] = append([]int64(nil), userIDs...)
	f.read[n.ID] = map[int64]bool{}
	return nil
}

func (f *fakeRepo) ListActiveUserIDs(_ context.Context, tenantID int64) ([]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int64(nil), f.activeAll[tenantID]...), nil
}

func (f *fakeRepo) ActiveUserIDs(_ context.Context, tenantID int64, ids []int64) ([]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []int64
	for _, id := range ids {
		if f.active[tenantID][id] {
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

func (f *fakeRepo) ListChannels(_ context.Context, tenantID int64) ([]ChannelConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.channels) == 0 {
		return []ChannelConfig{{TenantID: tenantID, Code: "inapp", Type: ChannelTypeInApp, Name: "站内通知", Enabled: true}}, nil
	}
	return append([]ChannelConfig(nil), f.channels...), nil
}

func (f *fakeRepo) GetChannel(_ context.Context, tenantID int64, code string) (*ChannelConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.channels {
		if f.channels[i].Code == code {
			cfg := f.channels[i]
			return &cfg, nil
		}
	}
	for _, builtin := range BuiltinChannels() {
		if builtin.Code == code {
			builtin.TenantID = tenantID
			return &builtin, nil
		}
	}
	return nil, nil
}

func (f *fakeRepo) UpsertChannel(_ context.Context, cfg ChannelConfig) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.channels {
		if f.channels[i].Code == cfg.Code {
			f.channels[i] = cfg
			return nil
		}
	}
	f.channels = append(f.channels, cfg)
	return nil
}

func (f *fakeRepo) SeedDefaultChannels(ctx context.Context, tenantID int64) error {
	for _, cfg := range BuiltinChannels() {
		cfg.TenantID = tenantID
		_ = f.UpsertChannel(ctx, cfg)
	}
	return nil
}

func (f *fakeRepo) UpdateRecipientChannels(_ context.Context, notificationID, userID int64, statuses map[string]DeliveryStatus) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.statuses[notificationID] == nil {
		f.statuses[notificationID] = map[int64]map[string]DeliveryStatus{}
	}
	f.statuses[notificationID][userID] = statuses
	return nil
}

func (f *fakeRepo) ListNotifications(_ context.Context, tenantID, userID int64, unreadOnly bool, page httpx.Pagination) ([]NotificationDTO, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var items []NotificationDTO
	for i := len(f.notifications) - 1; i >= 0; i-- {
		n := f.notifications[i]
		if n.TenantID != tenantID {
			continue
		}
		member := false
		for _, id := range f.recipients[n.ID] {
			if id == userID {
				member = true
				break
			}
		}
		if !member {
			continue
		}
		read := f.read[n.ID][userID]
		if unreadOnly && read {
			continue
		}
		dto := NotificationDTO{
			ID: idString(n.ID), Kind: n.Kind, Title: n.Title, Body: n.Body, Link: n.Link,
			Severity: n.Severity, CreatedAt: timeString(n.CreatedAt), Unread: !read,
		}
		if n.EventID > 0 {
			dto.EventID = idStringPtr(n.EventID)
		}
		items = append(items, dto)
	}
	total := int64(len(items))
	start := page.Offset()
	if start >= len(items) {
		return []NotificationDTO{}, total, nil
	}
	end := start + page.PageSize
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], total, nil
}

func (f *fakeRepo) UnreadCount(_ context.Context, tenantID, userID int64) (int64, error) {
	items, _, err := f.ListNotifications(context.Background(), tenantID, userID, true, httpx.Pagination{Page: 1, PageSize: httpx.MaxPageSize})
	return int64(len(items)), err
}

func (f *fakeRepo) MarkRead(_ context.Context, tenantID, userID, notificationID int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	found := false
	for _, n := range f.notifications {
		if n.ID == notificationID && n.TenantID == tenantID {
			for _, id := range f.recipients[n.ID] {
				if id == userID {
					found = true
				}
			}
		}
	}
	if !found {
		return false, nil
	}
	if f.read[notificationID] == nil {
		f.read[notificationID] = map[int64]bool{}
	}
	f.read[notificationID][userID] = true
	return true, nil
}

func (f *fakeRepo) MarkAllRead(_ context.Context, tenantID, userID int64) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var updated int64
	for _, n := range f.notifications {
		if n.TenantID != tenantID {
			continue
		}
		for _, id := range f.recipients[n.ID] {
			if id == userID && !f.read[n.ID][userID] {
				if f.read[n.ID] == nil {
					f.read[n.ID] = map[int64]bool{}
				}
				f.read[n.ID][userID] = true
				updated++
			}
		}
	}
	return updated, nil
}

func (f *fakeRepo) ListEvents(_ context.Context, tenantID int64, filter EventFilter, page httpx.Pagination) ([]EventDTO, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []EventDTO
	for i := len(f.events) - 1; i >= 0; i-- {
		ev := f.events[i]
		if ev.TenantID != tenantID {
			continue
		}
		if filter.EventKey != "" && ev.EventKey != filter.EventKey {
			continue
		}
		if filter.EntityType != "" && ev.EntityType != filter.EntityType {
			continue
		}
		if filter.Action != "" && ev.Action != filter.Action {
			continue
		}
		if filter.ActorID > 0 && ev.ActorID != filter.ActorID {
			continue
		}
		out = append(out, EventDTO{
			ID: idString(ev.ID), EventKey: ev.EventKey, EntityType: ev.EntityType,
			Action: ev.Action, Summary: ev.Summary, CreatedAt: timeString(ev.CreatedAt),
			Payload: PayloadMap(ev.Payload), ProcessedAt: timeStringPtr(ev.ProcessedAt),
		})
	}
	return out, int64(len(out)), nil
}

func newTestService(repo Repository) *Service {
	hub := NewHub(discardLogger())
	signer, _ := NewTicketSigner("0123456789abcdef0123456789abcdef", time.Minute,
		WithTicketNow(func() time.Time { return testNow }))
	return &Service{
		store: repo, ingest: repo,
		ids:           idgen.MustNew(1),
		now:           clock.Func(func() time.Time { return testNow }),
		logger:        discardLogger(),
		hub:           hub,
		channels:      NewDefaultRegistry(hub),
		tickets:       signer,
		retryAttempts: 1,
		enabled:       true,
	}
}

func auditRow(id int64, action string) AuditRow {
	return AuditRow{
		ID: id, TenantID: 1, UserID: 9, ActorName: "张三",
		Action: action, EntityType: "md_product", EntityID: id,
		AfterJSON: []byte(fmt.Sprintf(`{"name":"商品%d","code":"P%d"}`, id, id)),
		CreatedAt: testNow,
	}
}

func TestDispatchAdvancesCursorAndAvoidsDuplicates(t *testing.T) {
	repo := newFakeRepo()
	repo.tenants = []int64{1}
	repo.audit[1] = []AuditRow{auditRow(10, ActionCreate), auditRow(11, ActionUpdate)}
	svc := newTestService(repo)
	ctx := context.Background()

	count, err := svc.DispatchOnce(ctx)
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if count != 2 {
		t.Fatalf("processed = %d", count)
	}
	if repo.cursors[1] != 11 {
		t.Fatalf("cursor = %d", repo.cursors[1])
	}
	if len(repo.events) != 2 {
		t.Fatalf("events = %d", len(repo.events))
	}
	for _, ev := range repo.events {
		if ev.ProcessedAt == nil {
			t.Fatalf("event %d not processed", ev.ID)
		}
	}

	count, err = svc.DispatchOnce(ctx)
	if err != nil || count != 0 {
		t.Fatalf("second dispatch = %d, %v", count, err)
	}
	if len(repo.events) != 2 {
		t.Fatalf("duplicate events = %d", len(repo.events))
	}

	// Rewinding the cursor (for example after restoring a backup) must not
	// duplicate events because (tenant, source_audit) is the dedupe key.
	repo.cursors[1] = 0
	if _, err := svc.DispatchOnce(ctx); err != nil {
		t.Fatalf("rewind dispatch: %v", err)
	}
	if len(repo.events) != 2 {
		t.Fatalf("events after rewind = %d", len(repo.events))
	}
	if len(repo.notifications) != 0 {
		t.Fatalf("unexpected notifications = %d", len(repo.notifications))
	}
}

func TestRuleRecordAndBroadcastToggles(t *testing.T) {
	tests := []struct {
		name       string
		record     bool
		broadcast  bool
		wantEvents int
		wantNotify int
	}{
		{name: "off/off", record: false, broadcast: false, wantEvents: 0, wantNotify: 0},
		{name: "on/off", record: true, broadcast: false, wantEvents: 1, wantNotify: 0},
		{name: "off/on", record: false, broadcast: true, wantEvents: 0, wantNotify: 1},
		{name: "on/on", record: true, broadcast: true, wantEvents: 1, wantNotify: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeRepo()
			repo.tenants = []int64{1}
			repo.audit[1] = []AuditRow{auditRow(20, ActionCreate)}
			repo.activeAll[1] = []int64{1, 2}
			repo.rules[1] = map[string]Rule{
				"md_product.CREATE": {
					TenantID: 1, EventKey: "md_product.CREATE",
					RecordEnabled: tc.record, BroadcastEnabled: tc.broadcast,
					Recipients: Recipients{All: true}, Channels: []string{"inapp"},
				},
			}
			svc := newTestService(repo)
			if _, err := svc.DispatchOnce(context.Background()); err != nil {
				t.Fatalf("dispatch: %v", err)
			}
			if len(repo.events) != tc.wantEvents {
				t.Fatalf("events = %d, want %d", len(repo.events), tc.wantEvents)
			}
			if len(repo.notifications) != tc.wantNotify {
				t.Fatalf("notifications = %d, want %d", len(repo.notifications), tc.wantNotify)
			}
			if tc.wantNotify == 1 {
				n := repo.notifications[0]
				if tc.record && n.EventID == 0 {
					t.Fatalf("notification event id = 0, want recorded event")
				}
				if !tc.record && n.EventID != 0 {
					t.Fatalf("notification event id = %d, want 0", n.EventID)
				}
				if len(repo.recipients[n.ID]) != 2 {
					t.Fatalf("recipients = %v", repo.recipients[n.ID])
				}
			}
			if repo.cursors[1] != 20 {
				t.Fatalf("cursor = %d", repo.cursors[1])
			}
		})
	}
}

func TestResolveRecipientsAllAndExplicit(t *testing.T) {
	repo := newFakeRepo()
	repo.activeAll[1] = []int64{1, 2, 3}
	repo.active[1] = map[int64]bool{2: true, 4: true}
	svc := newTestService(repo)
	ctx := context.Background()

	ids, err := svc.resolveRecipients(ctx, 1, Recipients{All: true})
	if err != nil {
		t.Fatalf("all: %v", err)
	}
	if fmt.Sprint(ids) != "[1 2 3]" {
		t.Fatalf("all recipients = %v", ids)
	}
	ids, err = svc.resolveRecipients(ctx, 1, Recipients{UserIDs: []string{"2", "4", "9"}})
	if err != nil {
		t.Fatalf("explicit: %v", err)
	}
	if fmt.Sprint(ids) != "[2 4]" {
		t.Fatalf("explicit recipients = %v", ids)
	}
	ids, err = svc.resolveRecipients(ctx, 1, Recipients{})
	if err != nil || len(ids) != 0 {
		t.Fatalf("empty recipients = %v, %v", ids, err)
	}
}

func TestDispatchStopsAtFailingRow(t *testing.T) {
	repo := newFakeRepo()
	repo.tenants = []int64{1}
	repo.audit[1] = []AuditRow{auditRow(30, ActionCreate), auditRow(31, ActionUpdate)}
	repo.failEnsureAuditID = 31
	svc := newTestService(repo)
	ctx := context.Background()

	count, err := svc.DispatchOnce(ctx)
	if err == nil {
		t.Fatal("expected dispatch error")
	}
	if count != 1 {
		t.Fatalf("processed = %d", count)
	}
	if repo.cursors[1] != 30 {
		t.Fatalf("cursor = %d, want 30", repo.cursors[1])
	}
	if len(repo.events) != 1 {
		t.Fatalf("events = %d", len(repo.events))
	}

	repo.failEnsureAuditID = 0
	if _, err := svc.DispatchOnce(ctx); err != nil {
		t.Fatalf("retry dispatch: %v", err)
	}
	if repo.cursors[1] != 31 || len(repo.events) != 2 {
		t.Fatalf("cursor=%d events=%d", repo.cursors[1], len(repo.events))
	}
}

func TestBroadcastFailureRetriesWithoutDuplicate(t *testing.T) {
	repo := newFakeRepo()
	repo.tenants = []int64{1}
	repo.audit[1] = []AuditRow{auditRow(40, ActionCreate)}
	repo.activeAll[1] = []int64{1}
	repo.rules[1] = map[string]Rule{
		"md_product.CREATE": {
			TenantID: 1, EventKey: "md_product.CREATE",
			RecordEnabled: true, BroadcastEnabled: true,
			Recipients: Recipients{All: true}, Channels: []string{"inapp"},
		},
	}
	repo.failBroadcast = true
	svc := newTestService(repo)
	ctx := context.Background()

	if _, err := svc.DispatchOnce(ctx); err == nil {
		t.Fatal("expected broadcast error")
	}
	if repo.cursors[1] != 0 {
		t.Fatalf("cursor advanced after failure: %d", repo.cursors[1])
	}
	if len(repo.events) != 1 || repo.events[0].ProcessedAt != nil {
		t.Fatalf("event state = %+v", repo.events)
	}

	repo.failBroadcast = false
	if _, err := svc.DispatchOnce(ctx); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if len(repo.notifications) != 1 {
		t.Fatalf("notifications = %d", len(repo.notifications))
	}
	if repo.events[0].ProcessedAt == nil {
		t.Fatal("event not processed after retry")
	}
	if _, err := svc.DispatchOnce(ctx); err != nil {
		t.Fatalf("third dispatch: %v", err)
	}
	if len(repo.notifications) != 1 {
		t.Fatalf("duplicate notifications = %d", len(repo.notifications))
	}
}

func TestInAppDeliveryAndStatus(t *testing.T) {
	repo := newFakeRepo()
	repo.tenants = []int64{1}
	repo.audit[1] = []AuditRow{auditRow(50, ActionCreate)}
	repo.activeAll[1] = []int64{1}
	repo.rules[1] = map[string]Rule{
		"md_product.CREATE": {
			TenantID: 1, EventKey: "md_product.CREATE",
			RecordEnabled: true, BroadcastEnabled: true,
			Recipients: Recipients{All: true}, Channels: []string{"inapp"},
		},
	}
	svc := newTestService(repo)
	conn := newFakeConn(2)
	sub := svc.Hub().Subscribe(1, 1, conn)
	defer sub.Close()
	if _, err := svc.DispatchOnce(context.Background()); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	data := waitMessage(t, conn.ch)
	if !strings.Contains(string(data), `"notification"`) {
		t.Fatalf("message = %s", data)
	}
	status := repo.statuses[repo.notifications[0].ID][1]["inapp"]
	if status.Status != StatusDelivered {
		t.Fatalf("delivery status = %+v", status)
	}
}

func TestUnreadAndReadServices(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	repo.notifications = []*Notification{
		{ID: 1, TenantID: 1, Kind: KindEvent, Title: "一", Body: "b", Severity: SeverityInfo, CreatedAt: testNow},
		{ID: 2, TenantID: 1, Kind: KindEvent, Title: "二", Body: "b", Severity: SeverityInfo, CreatedAt: testNow},
	}
	repo.recipients[1] = []int64{7}
	repo.recipients[2] = []int64{7}
	repo.read[1] = map[int64]bool{}
	repo.read[2] = map[int64]bool{}
	ctx := context.Background()

	count, err := svc.UnreadCount(ctx, 1, 7)
	if err != nil || count != 2 {
		t.Fatalf("unread = %d, %v", count, err)
	}
	if err := svc.MarkRead(ctx, 1, 7, 1); err != nil {
		t.Fatalf("mark read: %v", err)
	}
	if err := svc.MarkRead(ctx, 1, 7, 1); err != nil {
		t.Fatalf("idempotent mark read: %v", err)
	}
	count, _ = svc.UnreadCount(ctx, 1, 7)
	if count != 1 {
		t.Fatalf("unread after read = %d", count)
	}
	updated, err := svc.MarkAllRead(ctx, 1, 7)
	if err != nil || updated != 1 {
		t.Fatalf("mark all = %d, %v", updated, err)
	}
	count, _ = svc.UnreadCount(ctx, 1, 7)
	if count != 0 {
		t.Fatalf("unread after all = %d", count)
	}
	err = svc.MarkRead(ctx, 1, 8, 1)
	e, ok := apperr.As(err)
	if !ok || e.Code != apperr.CodeNotFound {
		t.Fatalf("wrong-user mark read error = %v", err)
	}
}

func TestRuleSeedAndUpdate(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	ctx := context.Background()

	list, err := svc.Rules(ctx, 1)
	if err != nil {
		t.Fatalf("rules: %v", err)
	}
	if list.CatalogVersion != RuleCatalogVersion || len(list.Items) == 0 {
		t.Fatalf("catalog = %+v", list)
	}
	if _, ok := repo.rules[1]["biz_document.APPROVE"]; !ok {
		t.Fatal("default rules were not seeded")
	}

	updated, err := svc.UpdateRule(ctx, 1, "biz_document.APPROVE", RuleUpdate{
		RecordEnabled: true, BroadcastEnabled: true,
		Recipients: Recipients{UserIDs: []string{"5"}},
		Channels:   []string{"inapp"}, Severity: SeverityWarning,
	})
	if err != nil {
		t.Fatalf("update rule: %v", err)
	}
	if updated.Severity != SeverityWarning || updated.Recipients.All || len(updated.Recipients.UserIDs) != 1 {
		t.Fatalf("updated = %+v", updated)
	}

	_, err = svc.UpdateRule(ctx, 1, "biz_document.APPROVE", RuleUpdate{
		RecordEnabled: true, BroadcastEnabled: true, Channels: []string{"missing"},
	})
	e, ok := apperr.As(err)
	if !ok || e.Code != apperr.CodeValidation {
		t.Fatalf("unknown channel error = %v", err)
	}

	_, err = svc.UpdateRule(ctx, 1, "not-a-key", RuleUpdate{})
	if e, ok := apperr.As(err); !ok || e.Code != apperr.CodeValidation {
		t.Fatalf("bad key error = %v", err)
	}
}

func TestUpdateChannelMasksSecrets(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	ctx := context.Background()

	_, err := svc.UpdateChannel(ctx, 1, "wecom", ChannelUpdate{Enabled: true})
	if e, ok := apperr.As(err); !ok || e.Code != apperr.CodeValidation {
		t.Fatalf("incomplete config error = %v", err)
	}
	dto, err := svc.UpdateChannel(ctx, 1, "wecom", ChannelUpdate{
		Name: "企业微信", Enabled: true,
		Config: map[string]any{"corp_id": "corp", "agent_id": "7", "secret": "top"},
	})
	if err != nil {
		t.Fatalf("update channel: %v", err)
	}
	if dto.Config["secret"] != MaskValue {
		t.Fatalf("secret not masked: %v", dto.Config["secret"])
	}
	if dto.Config["corp_id"] != "corp" {
		t.Fatalf("corp_id = %v", dto.Config["corp_id"])
	}
	// Echoing the mask back must keep the stored secret.
	dto, err = svc.UpdateChannel(ctx, 1, "wecom", ChannelUpdate{
		Enabled: true,
		Config:  map[string]any{"secret": MaskValue, "corp_id": "corp2", "agent_id": "7"},
	})
	if err != nil {
		t.Fatalf("second update: %v", err)
	}
	if dto.Config["corp_id"] != "corp2" {
		t.Fatalf("corp_id not updated: %v", dto.Config["corp_id"])
	}
}

func TestTicketService(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	ticket, err := svc.IssueTicket(1, 7)
	if err != nil {
		t.Fatalf("ticket: %v", err)
	}
	if ticket.Ticket == "" || ticket.ExpiresIn != 60 {
		t.Fatalf("ticket = %+v", ticket)
	}
	claims, err := svc.tickets.Parse(ticket.Ticket)
	if err != nil || claims.UserID != 7 || claims.TenantID != 1 {
		t.Fatalf("claims = %+v, %v", claims, err)
	}
}
