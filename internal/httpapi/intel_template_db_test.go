package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Live-gated tests for POST /api/recommendations/{id}/draft-template (brain-campaign-loop
// T2b) — the flagship execution path. They drive the real handler over a real
// PostgresStore with a scripted/counting fast model. Gated on DATABASE_URL.
//
//	DATABASE_URL=… go test -run DraftTemplate ./internal/httpapi/ -v

// draftTemplate invokes the handler and returns the status + decoded body.
func (e intelTestEnv) draftTemplate(t *testing.T, wsID, recID string) (int, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	r := reqWithParams("POST", map[string]string{"id": recID}, wsID, "")
	e.s.draftRecommendationTemplate(w, r)
	var got map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	return w.Code, got
}

// entitleWhatsApp grants the workspace the live WhatsApp product (draft-template is gated).
func (e intelTestEnv) entitleWhatsApp(t *testing.T, wsID string) {
	t.Helper()
	if _, err := e.pool.Exec(e.ctx,
		`insert into workspace_products (workspace_id, sku, state) values ($1,'whatsapp','active')
		 on conflict (workspace_id, sku) do update set state='active'`, wsID); err != nil {
		t.Fatal(err)
	}
}

// approvedOriginTemplate seeds a Meta-approved Brain template for a capability (the reuse key).
func (e intelTestEnv) approvedOriginTemplate(t *testing.T, wsID, cap string) string {
	t.Helper()
	var id string
	if err := e.pool.QueryRow(e.ctx,
		`insert into marketing_templates (workspace_id, name, body, meta_template_name, meta_status, source, origin_capability)
		 values ($1,$2,'Hi {{1}}',$2,'approved','brain',$3) returning id`,
		wsID, "brain_"+cap+"_orig", cap).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// TestDraftTemplateNonCampaignLane400 — an inbox-lane rec has no broadcast template.
func TestDraftTemplateNonCampaignLane400(t *testing.T) {
	e := openIntelServer(t)
	wsID := e.ws(t)
	e.entitleWhatsApp(t, wsID)
	recID := e.rec(t, wsID, "reply_enquiry", "Reply to a waiting customer")

	code, _ := e.draftTemplate(t, wsID, recID)
	if code != http.StatusBadRequest {
		t.Fatalf("non-campaign-lane draft-template = %d, want 400", code)
	}
}

// TestDraftTemplateEntitlementGate — without the WhatsApp product live, drafting is 402.
func TestDraftTemplateEntitlementGate(t *testing.T) {
	e := openIntelServer(t)
	wsID := e.ws(t) // deliberately NOT entitled
	recID := e.rec(t, wsID, "winback_whatsapp", "Win back lapsed customers")

	code, _ := e.draftTemplate(t, wsID, recID)
	if code != http.StatusPaymentRequired {
		t.Fatalf("unentitled draft-template = %d, want 402", code)
	}
}

// TestDraftTemplateReuseZeroLLM — an approved Brain template for the capability is reused
// verbatim: the model is NEVER called, the response is "ready", and the reused template id
// is returned. Proves the 0-token second-time-on path (migration 0031).
func TestDraftTemplateReuseZeroLLM(t *testing.T) {
	llm := &scriptedLLM{} // no outputs — any call is a failure
	e := openIntelServerWith(t, llm)
	wsID := e.ws(t)
	e.entitleWhatsApp(t, wsID)
	e.bot(t, wsID, "wa-reuse", "999888010", false)
	e.winbackContact(t, wsID, "919811110001", "Devi")
	origID := e.approvedOriginTemplate(t, wsID, "winback_whatsapp")
	recID := e.rec(t, wsID, "winback_whatsapp", "Win back lapsed customers")

	code, got := e.draftTemplate(t, wsID, recID)
	if code != http.StatusOK {
		t.Fatalf("reuse draft-template = %d, want 200 (%v)", code, got)
	}
	if llm.calls != 0 {
		t.Errorf("model calls = %d, want 0 (an approved template must be reused)", llm.calls)
	}
	if got["mode"] != "ready" {
		t.Errorf("mode = %v, want ready", got["mode"])
	}
	if got["template_id"] != origID {
		t.Errorf("template_id = %v, want the reused %q", got["template_id"], origID)
	}
	assertFrozenTemplateShape(t, got)
	// One draft campaign was created, wired to the reused (approved) template — no new template.
	if n := e.count(t, `select count(*) from marketing_campaigns where workspace_id=$1 and status='draft'`, wsID); n != 1 {
		t.Errorf("draft campaigns = %d, want 1", n)
	}
	if n := e.count(t, `select count(*) from marketing_templates where workspace_id=$1`, wsID); n != 1 {
		t.Errorf("templates = %d, want 1 (reuse must not create a second)", n)
	}
}

// TestDraftTemplatePriceInjectionFallsToDefault — the SACRED cage end-to-end over the real
// store: a model that emits a price on BOTH attempts falls to the code-built default, and
// the PERSISTED template carries NO price and is an unsubmitted (draft) Brain template.
func TestDraftTemplatePriceInjectionFallsToDefault(t *testing.T) {
	priceJSON := `{"name":"deal","header_text":"","body":"Hi {{1}}, flat 50% off! ₹99 only","footer":"","buttons":["see_offers"]}`
	llm := &scriptedLLM{outputs: []string{priceJSON, priceJSON}}
	e := openIntelServerWith(t, llm)
	wsID := e.ws(t)
	e.entitleWhatsApp(t, wsID)
	e.bot(t, wsID, "wa-price", "999888011", false)
	e.winbackContact(t, wsID, "919822220001", "Asha")
	recID := e.rec(t, wsID, "winback_whatsapp", "Win back lapsed customers")

	code, got := e.draftTemplate(t, wsID, recID)
	if code != http.StatusOK {
		t.Fatalf("draft-template = %d, want 200 (%v)", code, got)
	}
	if llm.calls != 2 {
		t.Errorf("model calls = %d, want 2 (draft + one retry, then the code default)", llm.calls)
	}
	if got["mode"] != "template_drafted" {
		t.Errorf("mode = %v, want template_drafted", got["mode"])
	}
	// The persisted template must be price-free, source=brain, and UNSUBMITTED (draft).
	var body, source, status string
	if err := e.pool.QueryRow(e.ctx,
		`select body, source, meta_status from marketing_templates where workspace_id=$1`, wsID).
		Scan(&body, &source, &status); err != nil {
		t.Fatal(err)
	}
	if containsPrice(body) {
		t.Fatalf("a price was PERSISTED to the template body: %q", body)
	}
	if body != brainDefaultFor("winback_whatsapp").body {
		t.Errorf("persisted body = %q, want the code default", body)
	}
	if source != "brain" || status != "draft" {
		t.Errorf("persisted (source,meta_status) = (%q,%q), want (brain,draft) — the Brain never submits", source, status)
	}
}

// TestDraftTemplateDoubleClickIdempotent — two sequential draft-template calls create
// EXACTLY one template and one campaign; the second returns the same ids (idempotent) and
// makes no second model call. A campaign wired to an unsubmitted template composes with the
// T1 approved-template send guard: it can be created here but never sent until approved.
func TestDraftTemplateDoubleClickIdempotent(t *testing.T) {
	clean := `{"name":"comeback","header_text":"","body":"Hi {{1}}, we miss you! Come back soon 😊","footer":"","buttons":["order_again","see_offers"]}`
	llm := &scriptedLLM{outputs: []string{clean}}
	e := openIntelServerWith(t, llm)
	wsID := e.ws(t)
	e.entitleWhatsApp(t, wsID)
	e.bot(t, wsID, "wa-dc", "999888012", false)
	e.winbackContact(t, wsID, "919833330002", "Kiran")
	recID := e.rec(t, wsID, "winback_whatsapp", "Win back lapsed customers")

	code1, got1 := e.draftTemplate(t, wsID, recID)
	if code1 != http.StatusOK {
		t.Fatalf("first draft-template = %d, want 200 (%v)", code1, got1)
	}
	if got1["mode"] != "template_drafted" {
		t.Errorf("first mode = %v, want template_drafted", got1["mode"])
	}
	assertFrozenTemplateShape(t, got1)

	code2, got2 := e.draftTemplate(t, wsID, recID)
	if code2 != http.StatusOK {
		t.Fatalf("second draft-template = %d, want 200 (%v)", code2, got2)
	}
	if got2["template_id"] != got1["template_id"] || got2["campaign_id"] != got1["campaign_id"] {
		t.Errorf("second call ids = (%v,%v), want the same as (%v,%v)",
			got2["template_id"], got2["campaign_id"], got1["template_id"], got1["campaign_id"])
	}
	if llm.calls != 1 {
		t.Errorf("model calls = %d, want 1 (the idempotent re-click drafts nothing)", llm.calls)
	}
	if n := e.count(t, `select count(*) from marketing_templates where workspace_id=$1`, wsID); n != 1 {
		t.Errorf("templates = %d, want exactly 1", n)
	}
	if n := e.count(t, `select count(*) from marketing_campaigns where workspace_id=$1`, wsID); n != 1 {
		t.Errorf("campaigns = %d, want exactly 1", n)
	}
	// The wired template is a draft; the campaign is a draft — the Brain never sends.
	if n := e.count(t, `select count(*) from marketing_templates where workspace_id=$1 and meta_status='draft'`, wsID); n != 1 {
		t.Errorf("draft templates = %d, want 1 (unsubmitted)", n)
	}
	if n := e.count(t, `select count(*) from marketing_campaigns where workspace_id=$1 and status='draft'`, wsID); n != 1 {
		t.Errorf("draft campaigns = %d, want 1", n)
	}
}

// assertFrozenTemplateShape checks the response carries every frozen key the frontend
// builds against (the segment object + the builder deep link included).
func assertFrozenTemplateShape(t *testing.T, got map[string]any) {
	t.Helper()
	for _, k := range []string{"mode", "template_id", "campaign_id", "audience_count", "opted_in_count", "audience_sample", "segment", "builder_url"} {
		if _, ok := got[k]; !ok {
			t.Errorf("response missing frozen key %q: %v", k, got)
		}
	}
	seg, ok := got["segment"].(map[string]any)
	if !ok {
		t.Fatalf("segment is not an object: %v", got["segment"])
	}
	if _, ok := seg["id"]; !ok {
		t.Errorf("segment missing id: %v", seg)
	}
	if _, ok := seg["title"]; !ok {
		t.Errorf("segment missing title: %v", seg)
	}
}
