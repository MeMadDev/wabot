package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// guardServer wires a Postgres-shaped Server (previewTestStore satisfies bot.Store +
// marketing.CampaignStore/Store/Connection) with a real-but-unused WhatsApp client so
// sendCampaign clears its waClient() != nil check and reaches the campaign load. No
// products.Store is present, so the entitlement gate fails open (dev mode).
func guardServer(cs *fakeCampaignStore, tpl marketing.Template) *Server {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := &previewTestStore{
		fakeStore: &fakeStore{}, fakeCampaignStore: cs,
		templates: map[string]marketing.Template{"t1": tpl}, pnid: "pn1", connected: true,
	}
	proc := bot.NewProcessor(nil, nil, whatsapp.NewClient("tok"), nil, nil, nil, nil, nil, quiet)
	return &Server{store: store, processor: proc, log: quiet}
}

// TestSendCampaignApprovedTemplateGuard is the latent-hole regression: a campaign wired
// to a template that is no longer approved must be blocked BEFORE the atomic claim, so
// it never burns a per-recipient Meta rejection. An approved template proceeds to the
// send (202), carrying the campaign's audience selection through to the store.
func TestSendCampaignApprovedTemplateGuard(t *testing.T) {
	t.Run("pending template → 400 with the approval message, no claim", func(t *testing.T) {
		cs := newFakeCampaignStore()
		cs.campaigns["c1"] = &marketing.Campaign{
			ID: "c1", WorkspaceID: "wsA", TemplateID: "t1", Status: marketing.CampaignDraft,
		}
		cs.optedIn = contacts("919000000001")
		srv := guardServer(cs, marketing.Template{Body: "Hi", MetaStatus: marketing.TemplatePending})

		w := httptest.NewRecorder()
		srv.sendCampaign(w, reqWithParams("POST", map[string]string{"id": "c1"}, "wsA", ""))

		if w.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400 (body %s)", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), "waiting for WhatsApp approval") {
			t.Errorf("body = %s, want the approval-pending message", w.Body.String())
		}
		if got := cs.campaigns["c1"].Status; got != marketing.CampaignDraft {
			t.Errorf("campaign status = %q, want draft (a blocked send must not claim it)", got)
		}
	})

	t.Run("approved template proceeds to send (202) and passes the audience through", func(t *testing.T) {
		cs := newFakeCampaignStore()
		cs.campaigns["c1"] = &marketing.Campaign{
			ID: "c1", WorkspaceID: "wsA", TemplateID: "t1", Status: marketing.CampaignDraft,
			// A name binding + a nameless contact makes the detached worker record a
			// failed send WITHOUT a network call (CampaignFill.Resolve refuses it).
			Variables: []marketing.VariableBinding{{Kind: marketing.BindName}},
			Audience:  marketing.AudienceFilter{Segment: string(marketing.SegmentLapsedBuyers30d)},
		}
		cs.optedIn = contacts("919000000001")
		srv := guardServer(cs, marketing.Template{Body: "Hi {{1}}", MetaStatus: marketing.TemplateApproved})

		w := httptest.NewRecorder()
		srv.sendCampaign(w, reqWithParams("POST", map[string]string{"id": "c1"}, "wsA", ""))

		if w.Code != http.StatusAccepted {
			t.Fatalf("got %d, want 202 (approved template must pass the guard) — body %s", w.Code, w.Body.String())
		}
		if cs.lastFilter.Segment != string(marketing.SegmentLapsedBuyers30d) {
			t.Errorf("store received audience %+v, want the campaign's segment", cs.lastFilter)
		}
	})
}
