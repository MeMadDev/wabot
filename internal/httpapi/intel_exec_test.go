package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/intel"
	"github.com/memaddev/wabot/internal/llm"
)

// Live-gated tests for the send endpoint (POST /api/recommendations/{id}/send) and
// the draft endpoint's opted_in_count field — the S3 execution contract the frontend
// builds against (BRAIN_V2_PLAN §5.2, send-flow spec §1/§7). They drive the real
// handlers over a real PostgresStore and seed via a side pool. Gated on DATABASE_URL.
//
//	DATABASE_URL=… go test -run 'SendRecommendation|DraftRecommendation' ./internal/httpapi/ -v

// stubDrafter is a no-op fast model for the send-lane tests (the inbox/billing/none lanes
// never call the model; the template-draft tests inject their own scripted model).
type stubDrafter struct{}

func (stubDrafter) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return "Hi {name}, we miss you!", 0, nil
}
func (stubDrafter) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	return "{}", 0, nil
}

type intelTestEnv struct {
	s    *Server
	ps   *bot.PostgresStore
	pool *pgxpool.Pool
	ctx  context.Context
}

func openIntelServer(t *testing.T) intelTestEnv { return openIntelServerWith(t, stubDrafter{}) }

// openIntelServerWith is openIntelServer with a caller-supplied fast model — the
// template-draft tests inject a scripted/counting provider (price injection, reuse).
func openIntelServerWith(t *testing.T, fast llm.Provider) intelTestEnv {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live send-endpoint tests")
	}
	ctx := context.Background()
	ps, err := bot.NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ps.Close)
	if err := ps.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	s := &Server{store: ps, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	s.SetIntelEngine(intel.New(ps, intel.Models{Fast: fast}))
	return intelTestEnv{s: s, ps: ps, pool: pool, ctx: ctx}
}

func (e intelTestEnv) ws(t *testing.T) string {
	t.Helper()
	var wsID string
	if err := e.pool.QueryRow(e.ctx,
		`insert into workspaces (owner_id, name, growth_goals)
		 values (gen_random_uuid(),'itest-send','grow') returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.pool.Exec(e.ctx, `delete from workspaces where id=$1`, wsID) })
	return wsID
}

func (e intelTestEnv) bot(t *testing.T, wsID, id, phoneID string, disabled bool) {
	t.Helper()
	if _, err := e.pool.Exec(e.ctx,
		`insert into bots (id, name, workspace_id, phone_number_id, disabled)
		 values ($1,$1,$2, nullif($3,''), $4)`, id, wsID, phoneID, disabled); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.pool.Exec(e.ctx, `delete from bots where id=$1`, id) })
}

func (e intelTestEnv) rec(t *testing.T, wsID, cap, title string) string {
	t.Helper()
	var id string
	if err := e.pool.QueryRow(e.ctx,
		`insert into recommendations (workspace_id, capability_id, title, status)
		 values ($1,$2,$3,'approved') returning id`, wsID, cap, title).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// send invokes the handler and returns the decoded response + raw body.
func (e intelTestEnv) send(t *testing.T, wsID, recID, body string) (map[string]any, string) {
	t.Helper()
	w := httptest.NewRecorder()
	r := reqWithParams("POST", map[string]string{"id": recID}, wsID, body)
	e.s.sendRecommendation(w, r)
	raw := w.Body.String()
	if w.Code != 200 {
		t.Fatalf("send status = %d, body=%s", w.Code, raw)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("decode response: %v (%s)", err, raw)
	}
	return got, raw
}

// TestSendRecommendationInboxLane covers the inbox lane contract: nav target per
// capability, the executed status, the returned message, and the new bot_id field
// (the workspace's first NON-disabled bot). Also confirms the no-draft empty-message
// behaviour (TASK 2.4: empty is returned, there is no draft-on-empty).
func TestSendRecommendationInboxLane(t *testing.T) {
	e := openIntelServer(t)
	wsID := e.ws(t)
	// A disabled bot that sorts first by id (skipped) + the active one bot_id resolves to.
	e.bot(t, wsID, "aaa-disabled", "", true)
	e.bot(t, wsID, "bbb-active", "111222333", false)

	t.Run("reply_enquiry navigates to conversations with an edited message", func(t *testing.T) {
		recID := e.rec(t, wsID, "reply_enquiry", "Reply to a waiting customer")
		got, raw := e.send(t, wsID, recID, `{"message":"Hi there!"}`)
		if got["lane"] != intel.LaneInbox {
			t.Errorf("lane = %v, want inbox", got["lane"])
		}
		if got["nav"] != "conversations" {
			t.Errorf("nav = %v, want conversations", got["nav"])
		}
		if got["status"] != "executed" {
			t.Errorf("status = %v, want executed", got["status"])
		}
		if got["message"] != "Hi there!" {
			t.Errorf("message = %v, want the edited text", got["message"])
		}
		if got["bot_id"] != "bbb-active" {
			t.Errorf("bot_id = %v, want bbb-active (first non-disabled bot)", got["bot_id"])
		}
		// Inbox is per-person: no campaign/connected keys leak into it.
		if _, ok := got["campaign_id"]; ok {
			t.Errorf("inbox response must not carry campaign_id: %s", raw)
		}
		e.assertStatus(t, recID, "executed")
	})

	t.Run("address_complaint navigates to the reviews feedback tab", func(t *testing.T) {
		recID := e.rec(t, wsID, "address_complaint", "Make an unhappy customer happy")
		got, _ := e.send(t, wsID, recID, `{"message":"So sorry!"}`)
		if got["nav"] != "reviews_feedback" {
			t.Errorf("nav = %v, want reviews_feedback", got["nav"])
		}
	})

	t.Run("no prior draft + empty body returns an empty message (no draft-on-empty)", func(t *testing.T) {
		recID := e.rec(t, wsID, "reply_enquiry", "No draft yet")
		got, _ := e.send(t, wsID, recID, ``)
		if got["message"] != "" {
			t.Errorf("message = %v, want empty (no draft-on-empty)", got["message"])
		}
		if got["status"] != "executed" {
			t.Errorf("status = %v, want executed", got["status"])
		}
	})
}

// TestSendRecommendationCampaignLane400 proves the campaign lane is no longer executed via
// /send: broadcast recs are drafted through POST /recommendations/{id}/draft-template, so
// /send refuses them with 400 and never marks the rec executed.
func TestSendRecommendationCampaignLane400(t *testing.T) {
	e := openIntelServer(t)
	wsID := e.ws(t)
	recID := e.rec(t, wsID, "winback_whatsapp", "Win back lapsed customers")

	w := httptest.NewRecorder()
	r := reqWithParams("POST", map[string]string{"id": recID}, wsID, `{"message":"Come back!"}`)
	e.s.sendRecommendation(w, r)
	if w.Code != 400 {
		t.Fatalf("campaign /send = %d, want 400 (%s)", w.Code, w.Body.String())
	}
	// A refused send must not execute the rec (it stays actionable via draft-template).
	e.assertStatus(t, recID, "approved")
}

// TestSendRecommendationNoneLane covers the informational lane: restock_alert is
// acknowledged (executed), never sent — no nav, no campaign.
func TestSendRecommendationNoneLane(t *testing.T) {
	e := openIntelServer(t)
	wsID := e.ws(t)
	recID := e.rec(t, wsID, "restock_alert", "A best-seller is low")
	got, _ := e.send(t, wsID, recID, ``)
	if got["lane"] != intel.LaneNone {
		t.Errorf("lane = %v, want none (\"\")", got["lane"])
	}
	if got["status"] != "executed" {
		t.Errorf("status = %v, want executed", got["status"])
	}
	e.assertStatus(t, recID, "executed")
}

// TestSendRecommendationBillingLane covers the S5 cross-sell (billing) lane: it deep-links
// the OWNER to /billing for the pillar, marks the rec executed, and carries NO audience/
// campaign/PII. A re-send is refused (409) by the terminal-status gate.
func TestSendRecommendationBillingLane(t *testing.T) {
	e := openIntelServer(t)
	wsID := e.ws(t)
	recID := e.rec(t, wsID, "crosssell_website", "Add a simple website")

	got, raw := e.send(t, wsID, recID, ``)
	if got["lane"] != intel.LaneBilling {
		t.Errorf("lane = %v, want billing", got["lane"])
	}
	if got["product"] != "website" {
		t.Errorf("product = %v, want website", got["product"])
	}
	if got["url"] != "/billing?product=website" {
		t.Errorf("url = %v, want /billing?product=website", got["url"])
	}
	if got["status"] != "executed" {
		t.Errorf("status = %v, want executed", got["status"])
	}
	// No customer send surface: no audience/campaign keys, no phones key.
	for _, k := range []string{"campaign_id", "audience_count", "audience_sample", "nav"} {
		if _, ok := got[k]; ok {
			t.Errorf("billing lane must not carry %q: %s", k, raw)
		}
	}
	if strings.Contains(raw, `"phones"`) {
		t.Errorf("billing lane leaked a phones key: %s", raw)
	}
	e.assertStatus(t, recID, "executed")

	// Re-send is terminal → 409 (no second execution).
	w := httptest.NewRecorder()
	r := reqWithParams("POST", map[string]string{"id": recID}, wsID, ``)
	e.s.sendRecommendation(w, r)
	if w.Code != 409 {
		t.Errorf("re-send of an executed cross-sell: status = %d, want 409 (%s)", w.Code, w.Body.String())
	}
}

// TestSendRecommendationStatusGate proves the /send status gate: a dismissed or already-
// executed recommendation is terminal — sending it again is refused with 409, so a
// closed-out rec can't be re-blasted.
func TestSendRecommendationStatusGate(t *testing.T) {
	e := openIntelServer(t)
	wsID := e.ws(t)

	for _, status := range []string{"dismissed", "executed"} {
		t.Run(status, func(t *testing.T) {
			var recID string
			if err := e.pool.QueryRow(e.ctx,
				`insert into recommendations (workspace_id, capability_id, title, status)
				 values ($1,'winback_whatsapp','closed out',$2) returning id`, wsID, status).Scan(&recID); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			r := reqWithParams("POST", map[string]string{"id": recID}, wsID, `{"message":"hi"}`)
			e.s.sendRecommendation(w, r)
			if w.Code != 409 {
				t.Errorf("send of a %s rec: status = %d, want 409 (%s)", status, w.Code, w.Body.String())
			}
		})
	}
}

// --- seed helpers ---

// winbackContact seeds a lapsed-buyer profile (paid >30d ago, none in 30d — a winback
// candidate) AND an opted-in marketing contact at the same phone (so the tag bridge
// matches it as send-eligible).
func (e intelTestEnv) winbackContact(t *testing.T, wsID, phone, name string) {
	t.Helper()
	var pid string
	if err := e.pool.QueryRow(e.ctx,
		`insert into customer_profiles (workspace_id, phone_normalized, name) values ($1,$2,$3) returning id`,
		wsID, phone, name).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(e.ctx,
		`insert into orders (workspace_id, source, customer_profile_id, amount, status, payment_status, created_at)
		 values ($1,'web',$2,250000,'confirmed','paid', now()-make_interval(days=>40))`, wsID, pid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(e.ctx,
		`insert into marketing_contacts (workspace_id, phone, name, opt_in_status) values ($1,$2,$3,'opted_in')`,
		wsID, phone, name); err != nil {
		t.Fatal(err)
	}
}

func (e intelTestEnv) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(e.ctx, q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e intelTestEnv) assertStatus(t *testing.T, recID, want string) {
	t.Helper()
	var got string
	if err := e.pool.QueryRow(e.ctx, `select status from recommendations where id=$1`, recID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("rec status = %q, want %q", got, want)
	}
}
