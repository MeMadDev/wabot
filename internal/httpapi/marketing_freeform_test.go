package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/whatsapp"
)

var _ marketing.WindowStore = (*fakeCampaignStore)(nil)

// litVars returns a single literal binding — every recipient's {{1}} = value, so the
// resolved param is never empty (the send path proceeds).
func litVars(value string) []marketing.VariableBinding {
	return []marketing.VariableBinding{{Kind: marketing.BindLiteral, Value: value}}
}

// TestSendCampaignBatch_TransportRecording covers Smart Send routing: in-window
// recipients of an eligible template go free-form (SendAs, transport=freeform);
// everyone else takes the paid template (SendTemplate, transport=template).
func TestSendCampaignBatch_TransportRecording(t *testing.T) {
	cs := newFakeCampaignStore()
	cs.campaigns["c1"] = &marketing.Campaign{ID: "c1", Status: marketing.CampaignSending}
	sender := &fakeCampaignSender{}
	tpl := marketing.Template{Body: "Hello {{1}}"} // eligible: no header/buttons
	camp := marketing.Campaign{ID: "c1", Variables: litVars("world")}
	audience := contacts("A", "B", "C")
	inWindow := map[string]bool{"A": true, "C": true}

	sendCampaignBatch(cs, sender, whatsapp.TemplateMessage{}, tpl, "ws", "pnid", "tok",
		camp, audience, nil, true, inWindow, 0, nil)

	if got := sender.freeform; len(got) != 2 || got[0] != "A" || got[1] != "C" {
		t.Fatalf("free-form sent to %v, want [A C] (in-window)", got)
	}
	if got := sender.sent; len(got) != 1 || got[0] != "B" {
		t.Fatalf("template sent to %v, want [B] (out-of-window)", got)
	}
	rows, _ := cs.ListCampaignSends("ws", "c1")
	wantTransport := map[string]string{"A": marketing.TransportFreeform, "B": marketing.TransportTemplate, "C": marketing.TransportFreeform}
	for _, r := range rows {
		if r.Status != marketing.SendSent {
			t.Errorf("send to %s status = %q, want sent", r.Phone, r.Status)
		}
		if r.Transport != wantTransport[r.Phone] {
			t.Errorf("send to %s transport = %q, want %q", r.Phone, r.Transport, wantTransport[r.Phone])
		}
	}
}

// TestSendCampaignBatch_FreeformRetriesTemplate: a free-form send error retries ONCE
// with the paid template in the same run and records that outcome under
// transport=template — both when the retry succeeds and when it also fails.
func TestSendCampaignBatch_FreeformRetriesTemplate(t *testing.T) {
	tpl := marketing.Template{Body: "Hello {{1}}"}
	camp := marketing.Campaign{ID: "c1", Variables: litVars("world")}

	t.Run("freeform fails, template retry succeeds → sent + template", func(t *testing.T) {
		cs := newFakeCampaignStore()
		cs.campaigns["c1"] = &marketing.Campaign{ID: "c1"}
		sender := &fakeCampaignSender{failFreeform: map[string]bool{"A": true}}
		sendCampaignBatch(cs, sender, whatsapp.TemplateMessage{}, tpl, "ws", "pnid", "tok",
			camp, contacts("A"), nil, true, map[string]bool{"A": true}, 0, nil)

		if len(sender.freeform) != 0 || len(sender.sent) != 1 || sender.sent[0] != "A" {
			t.Fatalf("free-form=%v template=%v, want the template retry to carry A", sender.freeform, sender.sent)
		}
		rows, _ := cs.ListCampaignSends("ws", "c1")
		if len(rows) != 1 || rows[0].Status != marketing.SendSent || rows[0].Transport != marketing.TransportTemplate {
			t.Fatalf("row = %+v, want sent via template", rows)
		}
		if rows[0].WAMessageID == "" {
			t.Error("template retry succeeded but no wamid recorded")
		}
	})

	t.Run("freeform fails, template retry also fails → failed + template", func(t *testing.T) {
		cs := newFakeCampaignStore()
		cs.campaigns["c1"] = &marketing.Campaign{ID: "c1"}
		sender := &fakeCampaignSender{failFreeform: map[string]bool{"A": true}, fail: map[string]bool{"A": true}}
		sendCampaignBatch(cs, sender, whatsapp.TemplateMessage{}, tpl, "ws", "pnid", "tok",
			camp, contacts("A"), nil, true, map[string]bool{"A": true}, 0, nil)

		rows, _ := cs.ListCampaignSends("ws", "c1")
		if len(rows) != 1 || rows[0].Status != marketing.SendFailed || rows[0].Transport != marketing.TransportTemplate {
			t.Fatalf("row = %+v, want failed via template", rows)
		}
	})
}

// ── send-preview ─────────────────────────────────────────────────────────────

// previewTestStore satisfies bot.Store + marketing.CampaignStore/WindowStore (via the
// embedded fakes) plus marketing.Store (templates) + marketing.Connection, so the
// send-preview handler's type-asserts all resolve like Postgres mode.
var _ marketing.Store = (*previewTestStore)(nil)

type previewTestStore struct {
	*fakeStore
	*fakeCampaignStore
	templates map[string]marketing.Template
	pnid      string
	connected bool
}

// marketing.Store — only GetMarketingTemplate is exercised; the rest are stubs. It
// mirrors Postgres: a found template carries its id; a missing one is an error.
func (p *previewTestStore) GetMarketingTemplate(_, _, id string) (marketing.Template, error) {
	tpl, found := p.templates[id]
	if !found {
		return marketing.Template{}, fmt.Errorf("template not found")
	}
	tpl.ID = id
	return tpl, nil
}
func (p *previewTestStore) ListMarketingContacts(string, string) ([]marketing.Contact, error) {
	return nil, nil
}
func (p *previewTestStore) UpsertMarketingContact(string, string, marketing.Contact) (marketing.Contact, error) {
	return marketing.Contact{}, nil
}
func (p *previewTestStore) DeleteMarketingContact(string, string, string) error { return nil }
func (p *previewTestStore) ImportMarketingContacts(string, string, []marketing.Contact) (marketing.ImportResult, error) {
	return marketing.ImportResult{}, nil
}
func (p *previewTestStore) ListMarketingTemplates(string, string) ([]marketing.Template, error) {
	return nil, nil
}
func (p *previewTestStore) SaveMarketingTemplate(string, string, marketing.Template) (marketing.Template, error) {
	return marketing.Template{}, nil
}
func (p *previewTestStore) ReuseBrainTemplate(string, string) (marketing.Template, bool, error) {
	return marketing.Template{}, false, nil
}
func (p *previewTestStore) DeleteMarketingTemplate(string, string, string) error { return nil }
func (p *previewTestStore) SetMarketingTemplateMeta(_, _, _, _, _ string) error  { return nil }

// marketing.Connection
func (p *previewTestStore) MarketingCreds(string, string) (string, string, string, bool) {
	return p.pnid, "tok", "waba", p.connected
}
func (p *previewTestStore) SetMarketingTemplateFacts(_, _, _, _ string) error { return nil }
func (p *previewTestStore) SetMarketingWABA(string, string, string) error     { return nil }

func TestCampaignSendPreview(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))

	build := func(tpl marketing.Template, connected bool) *Server {
		cs := newFakeCampaignStore()
		cs.campaigns["c1"] = &marketing.Campaign{ID: "c1", WorkspaceID: "wsA", TemplateID: "t1"}
		cs.optedIn = contacts("A", "B", "C")
		cs.inWindow = map[string]bool{"A": true, "C": true}
		store := &previewTestStore{
			fakeStore: &fakeStore{}, fakeCampaignStore: cs,
			templates: map[string]marketing.Template{"t1": tpl}, pnid: "pn1", connected: connected,
		}
		return &Server{store: store, log: quiet, marketingRatePaise: 85}
	}
	decode := func(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		var got map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v (body %s)", err, w.Body.String())
		}
		return got
	}

	t.Run("eligible template estimates in-window savings", func(t *testing.T) {
		w := httptest.NewRecorder()
		build(marketing.Template{Body: "Hi"}, true).campaignSendPreview(w, reqWithParams("GET", map[string]string{"id": "c1"}, "wsA", ""))
		if w.Code != http.StatusOK {
			t.Fatalf("got %d, want 200 (%s)", w.Code, w.Body.String())
		}
		got := decode(t, w)
		want := map[string]float64{"count": 3, "in_window": 2, "est_savings_paise": 170, "rate_paise": 85}
		for k, v := range want {
			if got[k] != any(v) {
				t.Errorf("%s = %v, want %v", k, got[k], v)
			}
		}
		if got["freeform_eligible"] != true {
			t.Errorf("freeform_eligible = %v, want true", got["freeform_eligible"])
		}
	})

	t.Run("ineligible template → in_window and savings are 0, rate still reported", func(t *testing.T) {
		w := httptest.NewRecorder()
		// A video header has no free-form equivalent → ineligible.
		build(marketing.Template{HeaderFormat: marketing.HeaderVideo, HeaderMediaURL: "https://c/x.mp4", Body: "Hi"}, true).
			campaignSendPreview(w, reqWithParams("GET", map[string]string{"id": "c1"}, "wsA", ""))
		got := decode(t, w)
		want := map[string]float64{"count": 3, "in_window": 0, "est_savings_paise": 0, "rate_paise": 85}
		for k, v := range want {
			if got[k] != any(v) {
				t.Errorf("%s = %v, want %v", k, got[k], v)
			}
		}
		if got["freeform_eligible"] != false {
			t.Errorf("freeform_eligible = %v, want false", got["freeform_eligible"])
		}
	})

	t.Run("missing/deleted template → not eligible, in_window 0 (no over-stated savings)", func(t *testing.T) {
		cs := newFakeCampaignStore()
		cs.campaigns["c1"] = &marketing.Campaign{ID: "c1", WorkspaceID: "wsA", TemplateID: "gone"}
		cs.optedIn = contacts("A", "B", "C")
		cs.inWindow = map[string]bool{"A": true, "C": true}
		store := &previewTestStore{ // templates map has no "gone" → GetMarketingTemplate returns a zero Template
			fakeStore: &fakeStore{}, fakeCampaignStore: cs,
			templates: map[string]marketing.Template{}, pnid: "pn1", connected: true,
		}
		srv := &Server{store: store, log: quiet, marketingRatePaise: 85}
		w := httptest.NewRecorder()
		srv.campaignSendPreview(w, reqWithParams("GET", map[string]string{"id": "c1"}, "wsA", ""))
		if w.Code != http.StatusOK {
			t.Fatalf("got %d, want 200 (missing template must degrade, not 500)", w.Code)
		}
		got := decode(t, w)
		if got["freeform_eligible"] != false {
			t.Errorf("freeform_eligible = %v, want false for a missing template", got["freeform_eligible"])
		}
		want := map[string]float64{"count": 3, "in_window": 0, "est_savings_paise": 0, "rate_paise": 85}
		for k, v := range want {
			if got[k] != any(v) {
				t.Errorf("%s = %v, want %v", k, got[k], v)
			}
		}
	})

	t.Run("not connected → no window lookup, savings 0", func(t *testing.T) {
		w := httptest.NewRecorder()
		build(marketing.Template{Body: "Hi"}, false).campaignSendPreview(w, reqWithParams("GET", map[string]string{"id": "c1"}, "wsA", ""))
		got := decode(t, w)
		if got["in_window"] != any(float64(0)) || got["est_savings_paise"] != any(float64(0)) {
			t.Errorf("in_window/savings = %v/%v, want 0/0 when not connected", got["in_window"], got["est_savings_paise"])
		}
	})

	t.Run("foreign campaign is 404", func(t *testing.T) {
		w := httptest.NewRecorder()
		build(marketing.Template{Body: "Hi"}, true).campaignSendPreview(w, reqWithParams("GET", map[string]string{"id": "c1"}, "wsB", ""))
		if w.Code != http.StatusNotFound {
			t.Errorf("got %d, want 404 (cross-workspace)", w.Code)
		}
	})
}

// TestCampaignAnalytics_Savings: savings = confirmed free-form messages (delivered or
// read only) × the configured rate; a merely 'sent' free-form and any template send
// don't count.
func TestCampaignAnalytics_Savings(t *testing.T) {
	cs := newFakeCampaignStore()
	cs.campaigns["c1"] = &marketing.Campaign{ID: "c1", WorkspaceID: "wsA", Status: marketing.CampaignDone, CreatedAt: "2026-07-19T10:00:00Z"}
	cs.seedSendT("c1", "A", marketing.SendDelivered, marketing.TransportFreeform) // counts
	cs.seedSendT("c1", "B", marketing.SendRead, marketing.TransportFreeform)      // counts
	cs.seedSendT("c1", "C", marketing.SendSent, marketing.TransportFreeform)      // sent-only → excluded
	cs.seedSendT("c1", "D", marketing.SendDelivered, marketing.TransportTemplate) // template → excluded

	srv := &Server{
		store:              &analyticsTestStore{fakeStore: &fakeStore{}, fakeCampaignStore: cs},
		log:                slog.New(slog.NewTextHandler(io.Discard, nil)),
		marketingRatePaise: 50,
	}
	w := httptest.NewRecorder()
	srv.campaignAnalytics(w, reqWithParams("GET", map[string]string{"id": "c1"}, "wsA", ""))
	if w.Code != http.StatusOK {
		t.Fatalf("got %d, want 200 (%s)", w.Code, w.Body.String())
	}
	var got map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if got["freeform_delivered"] != any(float64(2)) {
		t.Errorf("freeform_delivered = %v, want 2 (delivered+read only)", got["freeform_delivered"])
	}
	if got["savings_paise"] != any(float64(100)) {
		t.Errorf("savings_paise = %v, want 100 (2 × 50)", got["savings_paise"])
	}
}
