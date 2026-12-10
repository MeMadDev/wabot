package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// draftTestStore satisfies bot.Store (embedded) plus marketing.Store +
// AutomationStore + Connection with real in-memory maps, so the atomic
// create→submit→link core actually persists and can be asserted on.
type draftTestStore struct {
	*fakeStore
	templates map[string]marketing.Template
	autos     map[string]marketing.Automation
	connected bool
	wabaID    string
	nextID    int
}

func newDraftTestStore() *draftTestStore {
	return &draftTestStore{
		fakeStore: &fakeStore{},
		templates: map[string]marketing.Template{},
		autos:     map[string]marketing.Automation{},
	}
}

// marketing.Store
func (d *draftTestStore) ListMarketingContacts(string, string) ([]marketing.Contact, error) {
	return nil, nil
}
func (d *draftTestStore) UpsertMarketingContact(string, string, marketing.Contact) (marketing.Contact, error) {
	return marketing.Contact{}, nil
}
func (d *draftTestStore) DeleteMarketingContact(string, string, string) error { return nil }
func (d *draftTestStore) ImportMarketingContacts(string, string, []marketing.Contact) (marketing.ImportResult, error) {
	return marketing.ImportResult{}, nil
}
func (d *draftTestStore) ListMarketingTemplates(string, string) ([]marketing.Template, error) {
	return nil, nil
}
func (d *draftTestStore) GetMarketingTemplate(_, _, id string) (marketing.Template, error) {
	return d.templates[id], nil
}
func (d *draftTestStore) ReuseBrainTemplate(string, string) (marketing.Template, bool, error) {
	return marketing.Template{}, false, nil
}
func (d *draftTestStore) SaveMarketingTemplate(_, _ string, t marketing.Template) (marketing.Template, error) {
	if t.ID == "" {
		d.nextID++
		t.ID = "tpl-" + string(rune('0'+d.nextID))
	}
	d.templates[t.ID] = t
	return t, nil
}
func (d *draftTestStore) DeleteMarketingTemplate(_, _, id string) error {
	delete(d.templates, id)
	return nil
}
func (d *draftTestStore) SetMarketingTemplateMeta(_, id, metaName, status, reason string) error {
	t := d.templates[id]
	t.MetaTemplateName = metaName
	t.MetaStatus = status
	t.MetaRejectReason = reason
	d.templates[id] = t
	return nil
}
func (d *draftTestStore) SetMarketingTemplateFacts(_, _, _, _ string) error { return nil }

// marketing.AutomationStore
func (d *draftTestStore) ListMarketingAutomations(string) ([]marketing.Automation, error) {
	out := make([]marketing.Automation, 0, len(d.autos))
	for _, a := range d.autos {
		out = append(out, a)
	}
	return out, nil
}
func (d *draftTestStore) GetMarketingAutomation(wsID, event string) (marketing.Automation, error) {
	if a, ok := d.autos[event]; ok {
		return a, nil
	}
	return marketing.Automation{WorkspaceID: wsID, Event: event}, nil
}
func (d *draftTestStore) SaveMarketingAutomation(wsID string, a marketing.Automation) error {
	a.WorkspaceID = wsID
	a.UpdatedAt = "2026-08-01T00:00:00Z"
	d.autos[a.Event] = a
	return nil
}

// marketing.Connection
func (d *draftTestStore) MarketingCreds(string, string) (string, string, string, bool) {
	return "pn1", "tok", d.wabaID, d.connected
}
func (d *draftTestStore) SetMarketingWABA(string, string, string) error { return nil }

// fakeCreator is the mocked Meta create-template call.
type fakeCreator struct {
	result whatsapp.CreateTemplateResult
	err    error
	called bool
	gotReq whatsapp.CreateTemplateRequest
}

func (f *fakeCreator) CreateTemplate(_ context.Context, _, _ string, req whatsapp.CreateTemplateRequest) (whatsapp.CreateTemplateResult, error) {
	f.called = true
	f.gotReq = req
	return f.result, f.err
}

func quietDraftServer(st *draftTestStore) *Server {
	return &Server{store: st, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// TestCreateAutomationTemplateNoWABA is the guard: with no connected WABA the endpoint
// must refuse with a clear, human-readable 400 (never a raw error) and never reach Meta.
func TestCreateAutomationTemplateNoWABA(t *testing.T) {
	st := newDraftTestStore() // connected == false
	body := `{"body":"Hi {customer_name}, your order {order_number} is confirmed.","draft_id":"order_confirmed_thanks"}`
	w := httptest.NewRecorder()
	quietDraftServer(st).createAutomationTemplate(w, reqWithParams("POST", map[string]string{"event": "order_confirmed"}, "wsA", body))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400 (body %s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "Connect your WhatsApp Business Account") {
		t.Errorf("body = %s, want the connect-WABA prompt", w.Body.String())
	}
}

func TestCreateAutomationTemplateUnknownEvent(t *testing.T) {
	st := newDraftTestStore()
	w := httptest.NewRecorder()
	quietDraftServer(st).createAutomationTemplate(w, reqWithParams("POST", map[string]string{"event": "order_refunded"}, "wsA", `{"body":"hi {customer_name} there"}`))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400 for an unknown event", w.Code)
	}
}

// TestSubmitAndLinkDraftTemplate proves the atomic link: the template is saved + marked
// pending, and the automation is wired to it while the owner's Enabled + free-form copy
// survive untouched.
func TestSubmitAndLinkDraftTemplate(t *testing.T) {
	t.Run("preserves a saved automation's enabled + free-form copy", func(t *testing.T) {
		st := newDraftTestStore()
		st.connected, st.wabaID = true, "waba1"
		st.autos["order_shipped"] = marketing.Automation{
			WorkspaceID: "wsA", Event: "order_shipped", Enabled: true,
			FreeformBody: "my own copy", UpdatedAt: "2026-01-01T00:00:00Z",
		}
		tpl, bindings, err := marketing.ConvertBody("order_shipped_x",
			"Hi {customer_name}, order {order_number} shipped from {store_name}.", "Glow")
		if err != nil {
			t.Fatalf("ConvertBody: %v", err)
		}
		creator := &fakeCreator{result: whatsapp.CreateTemplateResult{ID: "meta-1", Status: "PENDING"}}

		auto, saved, err := submitAndLinkDraftTemplate(context.Background(), st, st, "wsA", "order_shipped", tpl, bindings, "tok", "waba1", creator)
		if err != nil {
			t.Fatalf("submitAndLinkDraftTemplate: %v", err)
		}
		if !creator.called {
			t.Fatal("Meta CreateTemplate was never called")
		}
		if creator.gotReq.Category != "UTILITY" || creator.gotReq.Name != tpl.Name {
			t.Errorf("submitted req = %+v, want name %q + UTILITY", creator.gotReq, tpl.Name)
		}
		if saved.MetaStatus != marketing.TemplatePending {
			t.Errorf("template status = %q, want pending", saved.MetaStatus)
		}
		if auto.TemplateID != saved.ID || saved.ID == "" {
			t.Errorf("automation not linked: template id %q, automation.TemplateID %q", saved.ID, auto.TemplateID)
		}
		if len(auto.Variables) != len(bindings) {
			t.Errorf("automation has %d bindings, want %d", len(auto.Variables), len(bindings))
		}
		if !auto.Enabled {
			t.Error("Enabled was not preserved (want true)")
		}
		if auto.FreeformBody != "my own copy" {
			t.Errorf("FreeformBody = %q, want the owner's copy preserved", auto.FreeformBody)
		}
	})

	t.Run("an unsaved stage stays ON when first linked", func(t *testing.T) {
		st := newDraftTestStore()
		st.connected, st.wabaID = true, "waba1"
		tpl, bindings, _ := marketing.ConvertBody("order_confirmed_x", "Hi {customer_name}, order {order_number} confirmed.", "Glow")
		creator := &fakeCreator{result: whatsapp.CreateTemplateResult{ID: "meta-2", Status: "PENDING"}}

		auto, _, err := submitAndLinkDraftTemplate(context.Background(), st, st, "wsA", "order_confirmed", tpl, bindings, "tok", "waba1", creator)
		if err != nil {
			t.Fatalf("submitAndLinkDraftTemplate: %v", err)
		}
		if !auto.Enabled {
			t.Error("a first-time link of a default-on stage must stay enabled, got disabled")
		}
	})

	t.Run("a Meta failure rolls back the inserted template — no orphan row", func(t *testing.T) {
		st := newDraftTestStore()
		st.connected, st.wabaID = true, "waba1"
		tpl, bindings, _ := marketing.ConvertBody("order_delivered_x", "Hi {customer_name}, order {order_number} delivered.", "Glow")
		creator := &fakeCreator{err: errors.New("template name already exists")}

		_, _, err := submitAndLinkDraftTemplate(context.Background(), st, st, "wsA", "order_delivered", tpl, bindings, "tok", "waba1", creator)
		if err == nil {
			t.Fatal("expected the Meta error to propagate")
		}
		if len(st.templates) != 0 {
			t.Errorf("orphan template row left after rollback: %d rows", len(st.templates))
		}
		if a := st.autos["order_delivered"]; a.TemplateID != "" {
			t.Errorf("automation linked to a rolled-back template: %q", a.TemplateID)
		}
	})

	t.Run("a retry reuses the linked DRAFT row instead of minting a new one", func(t *testing.T) {
		st := newDraftTestStore()
		st.connected, st.wabaID = true, "waba1"
		st.templates["tpl-existing"] = marketing.Template{ID: "tpl-existing", Name: "order_shipped_x", MetaStatus: marketing.TemplateDraft}
		st.autos["order_shipped"] = marketing.Automation{
			WorkspaceID: "wsA", Event: "order_shipped", Enabled: true,
			TemplateID: "tpl-existing", UpdatedAt: "2026-01-01T00:00:00Z",
		}
		tpl, bindings, _ := marketing.ConvertBody("order_shipped_x", "Hi {customer_name}, order {order_number} shipped.", "Glow")
		creator := &fakeCreator{result: whatsapp.CreateTemplateResult{ID: "meta-9", Status: "PENDING"}}

		_, saved, err := submitAndLinkDraftTemplate(context.Background(), st, st, "wsA", "order_shipped", tpl, bindings, "tok", "waba1", creator)
		if err != nil {
			t.Fatalf("submit: %v", err)
		}
		if saved.ID != "tpl-existing" {
			t.Errorf("expected the existing draft row to be reused, got new id %q", saved.ID)
		}
		if len(st.templates) != 1 {
			t.Errorf("a retry must not mint a new row: %d rows", len(st.templates))
		}
	})

	t.Run("an approved linked template is never reused — a new row is minted", func(t *testing.T) {
		st := newDraftTestStore()
		st.connected, st.wabaID = true, "waba1"
		st.templates["tpl-appr"] = marketing.Template{ID: "tpl-appr", Name: "order_confirmed_x", MetaStatus: marketing.TemplateApproved}
		st.autos["order_confirmed"] = marketing.Automation{
			WorkspaceID: "wsA", Event: "order_confirmed", Enabled: true,
			TemplateID: "tpl-appr", UpdatedAt: "2026-01-01T00:00:00Z",
		}
		tpl, bindings, _ := marketing.ConvertBody("order_confirmed_new", "Hi {customer_name}, order {order_number} confirmed.", "Glow")
		creator := &fakeCreator{result: whatsapp.CreateTemplateResult{ID: "meta-10", Status: "PENDING"}}

		_, saved, err := submitAndLinkDraftTemplate(context.Background(), st, st, "wsA", "order_confirmed", tpl, bindings, "tok", "waba1", creator)
		if err != nil {
			t.Fatalf("submit: %v", err)
		}
		if saved.ID == "tpl-appr" {
			t.Error("an approved template must not be replaced in place")
		}
		if len(st.templates) != 2 {
			t.Errorf("a new row should be minted alongside the approved one: %d rows", len(st.templates))
		}
	})
}

func TestDraftSubmitError(t *testing.T) {
	dupStatus, dupErr := draftSubmitError(errors.New("Template Name (foo) already exists"))
	if dupStatus != http.StatusBadRequest {
		t.Errorf("duplicate name → %d, want 400", dupStatus)
	}
	if !strings.Contains(dupErr.Error(), "already exists") {
		t.Errorf("duplicate message = %q, want a friendly hint", dupErr.Error())
	}
	if s, _ := draftSubmitError(errors.New("network unreachable")); s != http.StatusBadGateway {
		t.Errorf("upstream error → %d, want 502", s)
	}
	// A local persistence failure is our fault → 500 with a save-retry message, NOT a
	// Meta-shaped status, even if its wrapped text mentions a constraint name.
	dbStatus, dbErr := draftSubmitError(fmt.Errorf("%w: duplicate key marketing_templates_ws_name_uniq", errDraftStore))
	if dbStatus != http.StatusInternalServerError {
		t.Errorf("DB store error → %d, want 500", dbStatus)
	}
	if strings.Contains(dbErr.Error(), "marketing_templates") {
		t.Errorf("DB error leaked internals to the user: %q", dbErr.Error())
	}
}
