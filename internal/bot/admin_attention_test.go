package bot

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/trial"
)

func TestEntitlementSource(t *testing.T) {
	for _, c := range []struct {
		sku    products.SKU
		state  products.State
		period string
		paid   bool
		want   string
	}{
		{products.WhatsApp, products.StateActive, "monthly", true, EntitlementSourcePaid},
		{products.PetShop, products.StateActive, products.PeriodTrial, false, EntitlementSourceTrial},
		{products.WhatsApp, products.StateActive, "", false, EntitlementSourceAdmin},
		{products.PetShop, products.StateTest, "", false, EntitlementSourceAdmin},
		{products.Website, products.StateTest, "", false, ""},
	} {
		if got := entitlementSource(c.sku, c.state, c.period, c.paid); got != c.want {
			t.Errorf("%s/%s/%q paid=%v: got %q, want %q", c.sku, c.state, c.period, c.paid, got, c.want)
		}
	}
}

func TestWhatsAppLiveFollowsSatisfies(t *testing.T) {
	for _, c := range []struct {
		ents []AdminEntitlement
		want bool
	}{
		{nil, false},
		{[]AdminEntitlement{{SKU: "whatsapp", State: "test"}}, false},
		{[]AdminEntitlement{{SKU: "whatsapp", State: "past_due"}}, true},
		{[]AdminEntitlement{{SKU: "pet_shop", State: "active"}}, true},
		{[]AdminEntitlement{{SKU: "all_access", State: "active"}}, true},
		{[]AdminEntitlement{{SKU: "website", State: "active"}}, false},
		{[]AdminEntitlement{{SKU: "pet_shop", State: "canceled"}}, false},
	} {
		if got := whatsAppLive(c.ents); got != c.want {
			t.Errorf("%+v: got %v, want %v", c.ents, got, c.want)
		}
	}
}

func kinds(items []AttentionItem) map[string]AttentionItem {
	out := map[string]AttentionItem{}
	for _, it := range items {
		out[it.Kind] = it
	}
	return out
}

func TestBuildAttention(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	ws := AdminWorkspaceDetail{ID: "w1", OwnerID: "o1", OwnerEmail: "a@x.test", Name: "Paw Shop", Vertical: VerticalPetShop,
		BotCount:     1,
		WhatsAppLive: true,
		Usage:        AdminUsage{Used: 10000, Limit: 10000, Blocked: true},
		Entitlements: []AdminEntitlement{
			{SKU: "pet_shop", State: "active", Period: products.PeriodTrial, EndsAt: at(50 * time.Hour)},
			{SKU: "whatsapp", State: "past_due", Period: "monthly", EndsAt: at(-24 * time.Hour)},
		},
		BoundNumbers: []AdminBoundNumber{{BotID: "b1", BotName: "Paws", WhatsAppNumber: "919800000001", Disabled: true}},
	}
	notLive := AdminWorkspaceDetail{ID: "w2", OwnerID: "o2", BotCount: 1,
		Usage:        AdminUsage{Used: 9500, Limit: 10000},
		Entitlements: []AdminEntitlement{{SKU: "pet_shop", State: "canceled", Period: products.PeriodTrial, EndsAt: at(-48 * time.Hour)}},
		BoundNumbers: []AdminBoundNumber{{BotID: "b2", PhoneNumberID: "PN2"}},
	}
	high := AdminWorkspaceDetail{ID: "w3", OwnerID: "o3", BotCount: 1, WhatsAppLive: true,
		Usage: AdminUsage{Used: 9000, Limit: 10000},
		// a trial that ended long ago and one ending after the window raise nothing
		Entitlements: []AdminEntitlement{
			{SKU: "pet_shop", State: "canceled", Period: products.PeriodTrial, EndsAt: at(-30 * 24 * time.Hour)},
			{SKU: "website", State: "active", Period: products.PeriodTrial, EndsAt: at(10 * 24 * time.Hour)},
		},
	}
	empty := AdminWorkspaceDetail{ID: "w4", OwnerID: "o4"}
	in := attentionInput{
		Workspaces: []AdminWorkspaceDetail{ws, notLive, high, empty},
		Requests: []trial.AdminRequest{{Request: trial.Request{ID: "r1", WorkspaceID: "w2", SKU: "pet_shop",
			ShopName: "Furry", City: "Pune", Note: "please", CreatedAt: now.Add(-time.Hour)}, OwnerID: "o2"}},
		Accounts: []attentionAccount{
			{ID: "o5", Email: "never@x.test", CreatedAt: now.Add(-72 * time.Hour)},
			{ID: "o4", WorkspaceID: "w4", CreatedAt: now.Add(-72 * time.Hour), LastSignInAt: at(-time.Hour), SignupVertical: "pet_shop"},
			{ID: "o1", WorkspaceID: "w1", CreatedAt: now.Add(-72 * time.Hour), LastSignInAt: at(-time.Hour)},
		},
		Failures: map[string]sendFailures{"w1": {Count: 3, TopReason: "Message undeliverable", Last: now.Add(-time.Minute)}},
	}
	got := buildAttention(in, now)

	type want struct{ ws, severity string }
	expect := map[string]want{
		AttentionLimitReached:  {"w1", SeverityNow},
		AttentionSendsFailing:  {"w1", SeverityNow},
		AttentionTrialEnding:   {"w1", SeveritySoon},
		AttentionRenewalDue:    {"w1", SeveritySoon},
		AttentionBotDisabled:   {"w1", SeverityFYI},
		AttentionNumberNotLive: {"w2", SeverityNow},
		AttentionTrialEnded:    {"w2", SeverityFYI},
		AttentionTrialRequest:  {"w2", SeverityNow},
		AttentionUsageHigh:     {"w3", SeveritySoon},
		AttentionNeverSignedIn: {"", SeverityFYI},
		AttentionNotSetUp:      {"w4", SeverityFYI},
	}
	if len(got) != len(expect) {
		t.Fatalf("got %d items, want %d: %+v", len(got), len(expect), got)
	}
	k := kinds(got)
	for kind, w := range expect {
		it, ok := k[kind]
		if !ok {
			t.Errorf("missing %s", kind)
			continue
		}
		if it.WorkspaceID != w.ws || it.Severity != w.severity {
			t.Errorf("%s: ws=%q severity=%q, want %q %q", kind, it.WorkspaceID, it.Severity, w.ws, w.severity)
		}
	}
	if it := k[AttentionTrialEnding]; it.DaysLeft == nil || *it.DaysLeft != 2 || it.SKU != "pet_shop" {
		t.Errorf("trial_ending detail: %+v", it)
	}
	if it := k[AttentionSendsFailing]; it.Failed != 3 || it.TopReason != "Message undeliverable" {
		t.Errorf("sends_failing detail: %+v", it)
	}
	if it := k[AttentionTrialRequest]; it.RequestID != "r1" || it.ShopName != "Furry" || it.Note != "please" {
		t.Errorf("trial_request detail: %+v", it)
	}
	if it := k[AttentionLimitReached]; it.Used != 10000 || it.Limit != 10000 || it.Business != "Paw Shop" {
		t.Errorf("limit_reached detail: %+v", it)
	}
	if it := k[AttentionNotSetUp]; it.SignupVertical != "pet_shop" || it.OwnerID != "o4" {
		t.Errorf("not_set_up detail: %+v", it)
	}
	if it := k[AttentionBotDisabled]; it.BotID != "b1" || it.Number != "919800000001" {
		t.Errorf("bot_disabled detail: %+v", it)
	}
	rank := map[string]int{SeverityNow: 0, SeveritySoon: 1, SeverityFYI: 2}
	for i := 1; i < len(got); i++ {
		if rank[got[i-1].Severity] > rank[got[i].Severity] {
			t.Fatalf("not ordered by severity at %d: %s before %s", i, got[i-1].Severity, got[i].Severity)
		}
	}
}

// With the go-live kill switch off a bound number replies anyway: no
// number_not_live row (it would be a false alarm).
func TestBuildAttentionPlanNotEnforced(t *testing.T) {
	old := EnforceWhatsAppPlan
	EnforceWhatsAppPlan = false
	t.Cleanup(func() { EnforceWhatsAppPlan = old })
	in := attentionInput{Workspaces: []AdminWorkspaceDetail{{ID: "w", BotCount: 1,
		BoundNumbers: []AdminBoundNumber{{BotID: "b", PhoneNumberID: "PN"}}}}}
	if got := buildAttention(in, time.Now()); len(got) != 0 {
		t.Fatalf("got %+v, want none", got)
	}
}

// countingQuerier counts round trips.
type countingQuerier struct {
	q adminQuerier
	n atomic.Int32
}

func (c *countingQuerier) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	c.n.Add(1)
	return c.q.Query(ctx, sql, args...)
}

// adminFixture is a workspace with one bot and an auth.users row for its owner.
func adminFixture(t *testing.T, s *PostgresStore, name string, lastSignIn *time.Time) (wsID, botID string) {
	t.Helper()
	wsID, botID = knowledgeWorkspace(t, s, name)
	w, err := s.GetWorkspace(wsID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(context.Background(),
		`insert into auth.users (id, email, last_sign_in_at) values ($1, $2, $3)`,
		w.OwnerID, name+"@example.test", lastSignIn); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.pool.Exec(context.Background(), `delete from auth.users where id=$1`, w.OwnerID) })
	return wsID, botID
}

func findDetail(t *testing.T, list []AdminWorkspaceDetail, id string) AdminWorkspaceDetail {
	t.Helper()
	for _, d := range list {
		if d.ID == id {
			return d
		}
	}
	t.Fatalf("workspace %s not listed", id)
	return AdminWorkspaceDetail{}
}

func TestAdminWorkspacesAccessPostgres(t *testing.T) {
	s := knowledgeTestStore(t)
	authUsersStandIn(t, s)
	ctx := context.Background()
	now := time.Now()
	signIn := now.Add(-3 * time.Hour).UTC().Truncate(time.Second)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	// A: WhatsApp granted by an admin (no end), number bound, limit used up.
	wsA, botA := adminFixture(t, s, "garments", &signIn)
	must(s.SetEntitlement(wsA, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}))
	_, err := s.pool.Exec(ctx, `update bots set phone_number_id=$2, whatsapp_number='919800000071' where id=$1`, botA, "PN-ADM-"+wsA[:8])
	must(err)
	_, err = s.pool.Exec(ctx, `insert into whatsapp_usage (workspace_id, month, sent) values ($1, $2, $3)`,
		wsA, usageMonth(now), IncludedMonthlyMessages)
	must(err)

	// B: a Pets free trial ending in 2 days, one inbound customer message.
	wsB, botB := adminFixture(t, s, "paws", nil)
	ends := now.Add(50 * time.Hour).UTC().Truncate(time.Second)
	must(s.SetEntitlement(wsB, products.Entitlement{SKU: products.PetShop, State: products.StateActive,
		Period: products.PeriodTrial, CurrentPeriodEnd: ends.Format(time.RFC3339)}))
	inbound := now.Add(-time.Hour).UTC().Truncate(time.Second)
	_, err = s.pool.Exec(ctx, `insert into messages (bot_id, wa_id, direction, body, created_at) values ($1, '919811111111', 'in', 'hi', $2)`, botB, inbound)
	must(err)

	cq := &countingQuerier{q: s.pool}
	list, err := listAdminWorkspaces(ctx, cq, now)
	must(err)
	queries := cq.n.Load()

	a := findDetail(t, list, wsA)
	if len(a.Entitlements) != 1 || a.Entitlements[0].Source != EntitlementSourceAdmin || a.Entitlements[0].EndsAt != nil || a.Entitlements[0].Period != "" {
		t.Errorf("A entitlements: %+v", a.Entitlements)
	}
	if !a.WhatsAppLive || !a.Usage.Blocked || a.Usage.Used != IncludedMonthlyMessages || a.Usage.Limit != IncludedMonthlyMessages {
		t.Errorf("A live/usage: live=%v usage=%+v", a.WhatsAppLive, a.Usage)
	}
	if len(a.BoundNumbers) != 1 || a.BoundNumbers[0].WhatsAppNumber != "919800000071" || a.BoundNumbers[0].BotID != botA {
		t.Errorf("A bound numbers: %+v", a.BoundNumbers)
	}
	if len(a.LiveNumbers) != 0 {
		t.Errorf("A is at its limit, yet live_numbers=%v", a.LiveNumbers)
	}
	if a.LastActiveAt == nil || !a.LastActiveAt.Equal(signIn) || a.LastInboundAt != nil {
		t.Errorf("A last active = %v (inbound %v), want the sign-in %v", a.LastActiveAt, a.LastInboundAt, signIn)
	}

	b := findDetail(t, list, wsB)
	if len(b.Entitlements) != 1 {
		t.Fatalf("B entitlements: %+v", b.Entitlements)
	}
	e := b.Entitlements[0]
	if e.Source != EntitlementSourceTrial || e.Period != products.PeriodTrial || e.EndsAt == nil || !e.EndsAt.Equal(ends) {
		t.Errorf("B trial entitlement: %+v", e)
	}
	if !b.WhatsAppLive || b.Usage.Blocked || b.Usage.Used != 0 {
		t.Errorf("B: a live pet_shop trial covers WhatsApp: live=%v usage=%+v", b.WhatsAppLive, b.Usage)
	}
	if b.LastActiveAt == nil || !b.LastActiveAt.Equal(inbound) || b.OwnerLastSignInAt != nil {
		t.Errorf("B last active = %v, want the inbound %v", b.LastActiveAt, inbound)
	}

	// The query count does not grow with the workspace count.
	wsC, _ := adminFixture(t, s, "salon", &signIn)
	must(s.SetEntitlement(wsC, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive, Period: "monthly",
		RazorpaySubscriptionID: "sub_x"}))
	cq2 := &countingQuerier{q: s.pool}
	list2, err := listAdminWorkspaces(ctx, cq2, now)
	must(err)
	if c := findDetail(t, list2, wsC); len(c.Entitlements) != 1 || c.Entitlements[0].Source != EntitlementSourcePaid {
		t.Errorf("C entitlements: %+v", c.Entitlements)
	}
	if cq2.n.Load() != queries {
		t.Errorf("queries grew with workspaces: %d then %d", queries, cq2.n.Load())
	}
	t.Logf("listAdminWorkspaces: %d queries for %d then %d workspaces", queries, len(list), len(list2))
}

func TestAdminAttentionPostgres(t *testing.T) {
	s := knowledgeTestStore(t)
	authUsersStandIn(t, s)
	ctx := context.Background()
	now := time.Now()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	signIn := now.Add(-time.Hour)
	ws, botID := adminFixture(t, s, "attn", &signIn)
	// Noon IST tomorrow: exactly 1 IST calendar day away at any time of day
	// (now+30h crossed two IST midnights after 18:00 IST).
	ist := now.In(attentionIST)
	tomorrowNoon := time.Date(ist.Year(), ist.Month(), ist.Day()+1, 12, 0, 0, 0, attentionIST)
	must(s.SetEntitlement(ws, products.Entitlement{SKU: products.PetShop, State: products.StateActive,
		Period: products.PeriodTrial, CurrentPeriodEnd: tomorrowNoon.UTC().Format(time.RFC3339)}))
	_, err := s.pool.Exec(ctx, `update bots set phone_number_id=$2, whatsapp_number='919800000072' where id=$1`, botID, "PN-ATT-"+ws[:8])
	must(err)
	_, err = s.pool.Exec(ctx, `insert into messages (bot_id, wa_id, direction, body, status, error_reason) values
		($1, '919822222222', 'out', 'a', 'failed', 'Message undeliverable'),
		($1, '919822222222', 'out', 'b', 'failed', 'Message undeliverable'),
		($1, '919822222222', 'out', 'c', 'failed', 'Re-engagement message'),
		($1, '919822222222', 'out', 'd', 'delivered', null)`, botID)
	must(err)
	_, err = s.pool.Exec(ctx, `insert into trial_requests (workspace_id, shop_name, city, whatsapp_phone, note)
		values ($1, 'Attn Pets', 'Pune', '919800000072', 'trial please')`, ws)
	must(err)
	if _, err := s.SetBotDisabled(ctx, botID, true); err != nil {
		t.Fatal(err)
	}

	items, err := s.AdminAttention(ctx)
	must(err)
	var mine []AttentionItem
	for _, it := range items {
		if it.WorkspaceID == ws {
			mine = append(mine, it)
		}
	}
	k := kinds(mine)
	for _, kind := range []string{AttentionTrialRequest, AttentionSendsFailing, AttentionTrialEnding, AttentionBotDisabled} {
		if _, ok := k[kind]; !ok {
			t.Errorf("missing %s in %+v", kind, mine)
		}
	}
	if it := k[AttentionSendsFailing]; it.Failed != 3 || it.TopReason != "Message undeliverable" {
		t.Errorf("sends_failing: %+v", it)
	}
	if it := k[AttentionTrialEnding]; it.DaysLeft == nil || *it.DaysLeft != 1 {
		t.Errorf("trial_ending: %+v", it)
	}
	if it := k[AttentionTrialRequest]; it.ShopName != "Attn Pets" || it.OwnerEmail != "attn@example.test" {
		t.Errorf("trial_request: %+v", it)
	}
	if len(mine) != 4 {
		t.Errorf("got %d items for the workspace, want 4: %+v", len(mine), mine)
	}
}

func TestSetBotDisabledPostgres(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, botID := knowledgeWorkspace(t, s, "pause")
	cfg, err := s.SetBotDisabled(ctx, botID, true)
	if err != nil || !cfg.AdminPaused || cfg.Disabled || cfg.WorkspaceID != ws || cfg.SystemPrompt != "x" {
		t.Fatalf("pause: cfg=%+v err=%v", cfg, err)
	}
	got, err := s.Get(botID)
	if err != nil || !got.AdminPaused || got.Disabled {
		t.Fatalf("stored admin_paused=%v disabled=%v err=%v", got.AdminPaused, got.Disabled, err)
	}
	if cfg, err = s.SetBotDisabled(ctx, botID, false); err != nil || cfg.AdminPaused || cfg.Disabled {
		t.Fatalf("resume: cfg=%+v err=%v", cfg, err)
	}
	for _, id := range []string{"no-such-bot-zz", "../etc", ""} {
		if _, err := s.SetBotDisabled(ctx, id, true); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: err=%v, want ErrNotFound", id, err)
		}
	}
	if _, err := s.SetBotDisabled(ctx, MeeraBotID, true); !errors.Is(err, ErrPauseRefused) {
		t.Errorf("pause Meera: err=%v, want ErrPauseRefused", err)
	}
}

// The owner's on/off (disabled) and the admin pause (admin_paused) are
// independent: owner saves and reconnects never touch admin_paused, the admin
// pause never touches disabled, and a resume restores the owner's choice.
func TestAdminPauseSurvivesOwnerWritesPostgres(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, botID := knowledgeWorkspace(t, s, "adminpause")
	stored := func(step string, wantDisabled, wantPaused bool) {
		t.Helper()
		got, err := s.GetInWorkspace(botID, ws)
		if err != nil || got.Disabled != wantDisabled || got.AdminPaused != wantPaused {
			t.Fatalf("%s: disabled=%v admin_paused=%v err=%v, want %v/%v",
				step, got.Disabled, got.AdminPaused, err, wantDisabled, wantPaused)
		}
	}
	ownerSave := func(step string, disabled bool) {
		t.Helper()
		cfg, err := s.GetInWorkspace(botID, ws)
		if err != nil {
			t.Fatal(err)
		}
		cfg.Disabled, cfg.AdminPaused = disabled, false // an owner body cannot clear the pause
		if _, err := s.SaveInWorkspace(cfg, ws); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	pause := func(step string, on bool) {
		t.Helper()
		if _, err := s.SetBotDisabled(ctx, botID, on); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	pnid := "itest-pnid-" + ws[:8]
	if err := s.ConnectBotNumber(ws, "", botID, pnid); err != nil {
		t.Fatal(err)
	}
	stored("connected", false, false)

	// N6: owner off -> admin pause -> admin resume -> still off.
	ownerSave("owner off", true)
	pause("admin pause", true)
	stored("owner off + admin pause", true, true)
	pause("admin resume", false)
	stored("admin resume keeps owner off", true, false)

	// owner on -> pause -> resume -> on.
	ownerSave("owner on", false)
	pause("admin pause", true)
	stored("owner on + admin pause", false, true)
	pause("admin resume", false)
	stored("admin resume, owner on", false, false)

	// While paused: owner saves change only their own flag; a same-number
	// reconnect leaves both flags alone.
	pause("admin pause", true)
	ownerSave("owner off while paused", true)
	stored("owner off while paused", true, true)
	if err := s.ConnectBotNumber(ws, "", botID, pnid); err != nil {
		t.Fatal(err)
	}
	stored("reconnect while paused keeps owner off", true, true)
	ownerSave("owner on while paused", false)
	stored("owner on while paused", false, true)
	pause("admin resume", false)
	stored("resume after owner on", false, false)

	// Unpaused: a reconnect turns an owner-off bot on, as before.
	ownerSave("owner off", true)
	if err := s.ConnectBotNumber(ws, "", botID, pnid); err != nil {
		t.Fatal(err)
	}
	stored("reconnect turns an owner-off bot on", false, false)
}

// Both owner delete paths refuse an admin-paused bot and delete nothing.
func TestDeleteRefusedWhileAdminPausedPostgres(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, botID := knowledgeWorkspace(t, s, "pausedelete")
	if _, err := s.SetBotDisabled(ctx, botID, true); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteInWorkspace(botID, ws); !errors.Is(err, ErrAdminPaused) {
		t.Fatalf("DeleteInWorkspace: err=%v, want ErrAdminPaused", err)
	}
	if err := s.Delete(botID); !errors.Is(err, ErrAdminPaused) {
		t.Fatalf("Delete: err=%v, want ErrAdminPaused", err)
	}
	if _, err := s.GetInWorkspace(botID, ws); err != nil {
		t.Fatalf("refused delete removed the bot: %v", err)
	}
	if err := s.DeleteInWorkspace("no-such-bot-zz", ws); err != nil {
		t.Fatalf("missing bot: err=%v, want nil", err)
	}
	if _, err := s.SetBotDisabled(ctx, botID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteInWorkspace(botID, ws); err != nil {
		t.Fatalf("delete after resume: %v", err)
	}
	if _, err := s.GetInWorkspace(botID, ws); err == nil {
		t.Fatal("bot still exists after delete")
	}
}

// An admin-paused bot keeps its number on every write path: an owner save that
// clears or changes phone_number_id and a WhatsApp connect to another number
// write nothing and return ErrAdminPaused; the same number still saves. After an
// admin resume the number can change again.
func TestAdminPausedBotKeepsNumberPostgres(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, botID := knowledgeWorkspace(t, s, "pausenum")
	pnid, other := "itest-keep-"+ws[:8], "itest-other-"+ws[:8]
	if err := s.ConnectBotNumber(ws, "", botID, pnid); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetBotDisabled(ctx, botID, true); err != nil {
		t.Fatal(err)
	}
	number := func(step, want string) {
		t.Helper()
		got, err := s.GetInWorkspace(botID, ws)
		if err != nil || got.PhoneNumberID != want || !got.AdminPaused {
			t.Fatalf("%s: number=%q admin_paused=%v err=%v, want %q and paused", step, got.PhoneNumberID, got.AdminPaused, err, want)
		}
	}
	cfg, err := s.GetInWorkspace(botID, ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, pn := range []string{"", other} {
		c := cfg
		c.PhoneNumberID, c.Name = pn, "renamed"
		if _, err := s.SaveInWorkspace(c, ws); !errors.Is(err, ErrAdminPaused) {
			t.Fatalf("owner save number %q on paused bot: err=%v, want ErrAdminPaused", pn, err)
		}
		number("owner save number "+pn, pnid)
	}
	if got, _ := s.GetInWorkspace(botID, ws); got.Name == "renamed" {
		t.Fatal("refused save still wrote other fields")
	}
	if err := s.ConnectBotNumber(ws, "", botID, other); !errors.Is(err, ErrAdminPaused) {
		t.Fatalf("connect another number on paused bot: err=%v, want ErrAdminPaused", err)
	}
	number("connect another number", pnid)

	c := cfg
	c.Name = "same number edit"
	if _, err := s.SaveInWorkspace(c, ws); err != nil {
		t.Fatalf("owner save, same number, paused bot: %v", err)
	}
	number("owner save same number", pnid)

	c.PhoneNumberID = ""
	c.ID = "no-such-bot-" + ws[:8]
	if _, err := s.SaveInWorkspace(c, ws); err != nil {
		t.Fatalf("a new number-less bot still saves: %v", err)
	}

	if _, err := s.SetBotDisabled(ctx, botID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.ConnectBotNumber(ws, "", botID, other); err != nil {
		t.Fatalf("connect another number after resume: %v", err)
	}
	cfg, _ = s.GetInWorkspace(botID, ws)
	cfg.PhoneNumberID = ""
	if _, err := s.SaveInWorkspace(cfg, ws); err != nil {
		t.Fatalf("clear number after resume: %v", err)
	}
}

// Either flag silences a bot: the processor, the live-number list and the
// attention list all treat owner-off and admin-paused alike, and bot_disabled
// says which one it is.
func TestSilencedEitherFlag(t *testing.T) {
	for _, c := range []struct {
		disabled, paused, silenced bool
	}{{false, false, false}, {true, false, true}, {false, true, true}, {true, true, true}} {
		cfg := BotConfig{Disabled: c.disabled, AdminPaused: c.paused}
		if cfg.Silenced() != c.silenced || cfg.toBot().Silenced() != c.silenced {
			t.Errorf("disabled=%v admin_paused=%v: silenced=%v, want %v", c.disabled, c.paused, cfg.Silenced(), c.silenced)
		}
	}

	bots := []BotConfig{
		{ID: "on", PhoneNumberID: "P1", WhatsAppNumber: "919800000001"},
		{ID: "owner-off", PhoneNumberID: "P2", WhatsAppNumber: "919800000002", Disabled: true},
		{ID: "paused", PhoneNumberID: "P3", WhatsAppNumber: "919800000003", AdminPaused: true},
	}
	bound, live := boundNumbers(bots, true)
	if len(bound) != 3 || len(live) != 1 || live[0] != "919800000001" {
		t.Fatalf("live numbers = %v (bound %d), want only the unsilenced bot", live, len(bound))
	}
	if !bound[2].AdminPaused || bound[2].Disabled || !bound[1].Disabled || bound[1].AdminPaused {
		t.Fatalf("bound flags: %+v", bound)
	}

	ws := AdminWorkspaceDetail{ID: "w1", OwnerID: "o1", WhatsAppLive: true, BoundNumbers: bound}
	paused := map[string]bool{}
	for _, it := range buildAttention(attentionInput{Workspaces: []AdminWorkspaceDetail{ws}}, time.Now()) {
		if it.Kind == AttentionBotDisabled {
			paused[it.BotID] = it.PausedByAdmin
		}
	}
	if len(paused) != 2 || paused["owner-off"] || !paused["paused"] {
		t.Fatalf("bot_disabled items (bot → paused_by_admin) = %v, want owner-off:false paused:true", paused)
	}
}
