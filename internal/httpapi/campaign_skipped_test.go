package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
)

// A recipient the campaign refuses before calling Meta is "skipped", not
// "failed": the report then matches Review's "N will be skipped". Meta's own
// errors stay failed; skips are never metered or gated on; a phone counts in
// one kind at most (sent, then failed, then skipped); Resume re-resolves a
// skip and forgets the skip of a contact who left the audience.

// graphFailFor answers 400 for Graph sends to one phone and passes every other
// call to next.
type graphFailFor struct {
	phone string
	next  http.RoundTripper
}

func (g *graphFailFor) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.HasSuffix(r.URL.Host, "facebook.com") && r.Body != nil {
		raw, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(strings.NewReader(string(raw)))
		if g.phone != "" && strings.Contains(string(raw), `"to":"`+g.phone+`"`) {
			return &http.Response{StatusCode: http.StatusBadRequest, Request: r,
				Header: http.Header{"Content-Type": {"application/json"}},
				Body:   io.NopCloser(strings.NewReader(`{"error":{"message":"Recipient phone number not in allowed list","code":131030}}`))}, nil
		}
	}
	return g.next.RoundTrip(r)
}

type campaignReport struct {
	Campaign struct {
		TotalCount   int  `json:"total_count"`
		SentCount    int  `json:"sent_count"`
		FailedCount  int  `json:"failed_count"`
		SkippedCount *int `json:"skipped_count"`
	} `json:"campaign"`
}

func (r campaignReport) skipped() int {
	if r.Campaign.SkippedCount == nil {
		return 0
	}
	return *r.Campaign.SkippedCount
}

// skipHarness drives one campaign through the real router.
type skipHarness struct {
	t  *testing.T
	f  sendFixture
	id string
}

func (h skipHarness) upsert(phone, name, order string, tags ...string) {
	h.t.Helper()
	// Tags non-nil, so an upsert with none clears them (a nil slice keeps them).
	c := marketing.Contact{Phone: phone, Name: name, OptInStatus: marketing.OptedIn, OptInSource: marketing.SourceManual, Tags: append([]string{}, tags...)}
	if order != "" {
		c.Attributes = map[string]string{"order": order}
	}
	if _, err := h.f.pg.UpsertMarketingContact(h.f.ws, bot.VerticalNone, c); err != nil {
		h.t.Fatal(err)
	}
}

func newSkipHarness(t *testing.T, f sendFixture, tags []string) skipHarness {
	t.Helper()
	tplID := seedTemplate(t, f.pg, f.ws, bot.VerticalNone, headerTpl(), marketing.TemplateApproved)
	b := headerBindings()
	w := modeDo(t, f.h, http.MethodPost, "/api/marketing/campaigns", map[string]any{
		"name": "Mixed", "template_id": tplID, "variables": b.Body, "header_variables": b.Header, "url_variables": b.URL,
		"tags": tags,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create = %d %s", w.Code, w.Body)
	}
	var created struct{ ID string }
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	return skipHarness{t: t, f: f, id: created.ID}
}

func (h skipHarness) drain() {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := h.f.s.Drain(ctx); err != nil {
		h.t.Fatal(err)
	}
}

func (h skipHarness) post(path string) {
	h.t.Helper()
	if w := modeDo(h.t, h.f.h, http.MethodPost, "/api/marketing/campaigns/"+h.id+path, nil); w.Code != http.StatusAccepted {
		h.t.Fatalf("%s = %d %s", path, w.Code, w.Body)
	}
	h.drain()
}

func (h skipHarness) resume() {
	h.t.Helper()
	if err := h.f.pg.SetMarketingCampaignStatus(h.f.ws, h.id, marketing.CampaignPartial); err != nil {
		h.t.Fatal(err)
	}
	h.post("/resume")
}

// rows maps phone to its row statuses, oldest first.
func (h skipHarness) rows() map[string][]marketing.CampaignSend {
	h.t.Helper()
	sends, err := h.f.pg.ListCampaignSends(h.f.ws, h.id)
	if err != nil {
		h.t.Fatal(err)
	}
	out := map[string][]marketing.CampaignSend{}
	for _, s := range sends {
		out[s.Phone] = append(out[s.Phone], s)
	}
	return out
}

// report reads the campaign and checks the invariants every state must hold:
// sent + failed + skipped ≤ total, and a skipped row is the phone's only row.
func (h skipHarness) report() campaignReport {
	h.t.Helper()
	w := modeDo(h.t, h.f.h, http.MethodGet, "/api/marketing/campaigns/"+h.id, nil)
	if w.Code != http.StatusOK {
		h.t.Fatalf("get = %d %s", w.Code, w.Body)
	}
	var r campaignReport
	if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
		h.t.Fatal(err)
	}
	if c := r.Campaign; c.SentCount+c.FailedCount+r.skipped() > c.TotalCount {
		h.t.Fatalf("sent %d + failed %d + skipped %d > total %d", c.SentCount, c.FailedCount, r.skipped(), c.TotalCount)
	}
	for phone, rs := range h.rows() {
		for _, s := range rs {
			if s.Status == marketing.SendSkipped && len(rs) != 1 {
				h.t.Fatalf("%s has a skipped row beside others: %+v", phone, rs)
			}
		}
	}
	return r
}

func (h skipHarness) want(r campaignReport, total, sent, failed, skipped int) {
	h.t.Helper()
	if c := r.Campaign; c.TotalCount != total || c.SentCount != sent || c.FailedCount != failed || r.skipped() != skipped {
		h.t.Fatalf("total/sent/failed/skipped = %d/%d/%d/%d, want %d/%d/%d/%d",
			c.TotalCount, c.SentCount, c.FailedCount, r.skipped(), total, sent, failed, skipped)
	}
}

func onlyStatus(t *testing.T, rs []marketing.CampaignSend, statuses ...string) {
	t.Helper()
	if len(rs) != len(statuses) {
		t.Fatalf("rows = %+v, want statuses %v", rs, statuses)
	}
	for i, s := range rs {
		if s.Status != statuses[i] {
			t.Fatalf("rows = %+v, want statuses %v", rs, statuses)
		}
	}
}

func TestCampaignSkippedRecipientsDB(t *testing.T) {
	f := newSendFixture(t)
	old := http.DefaultTransport
	failing := &graphFailFor{phone: "919811100043", next: old}
	http.DefaultTransport = failing
	t.Cleanup(func() { http.DefaultTransport = old })

	const sendable, refused, metaErr, leaver = "919811100041", "919811100042", "919811100043", "919811100044"
	h := newSkipHarness(t, f, []string{"vip"})
	h.upsert(sendable, "Asha", "A1", "vip")
	h.upsert(refused, "Bina", "", "vip") // no order value and no fallback: refused before Meta
	h.upsert(metaErr, "Chetan", "C1", "vip")
	h.upsert(leaver, "Dev", "", "vip") // refused, then leaves the audience

	h.post("/send")
	rows := h.rows()
	onlyStatus(t, rows[sendable], marketing.SendSent)
	onlyStatus(t, rows[refused], marketing.SendSkipped)
	onlyStatus(t, rows[metaErr], marketing.SendFailed)
	onlyStatus(t, rows[leaver], marketing.SendSkipped)
	if r := rows[refused][0]; r.WAMessageID != "" || r.ErrorReason != `blank 2 in the message: this contact has no "order" value` {
		t.Fatalf("refused row = %+v", r)
	}
	if !strings.Contains(rows[metaErr][0].ErrorReason, "not in allowed list") {
		t.Fatalf("meta-error row = %+v", rows[metaErr][0])
	}
	if _, reached := componentsByRecipient(t, f.g)[refused]; reached {
		t.Fatal("a skipped recipient reached Graph")
	}
	h.want(h.report(), 4, 1, 1, 2)

	w := modeDo(t, f.h, http.MethodGet, "/api/marketing/campaigns/"+h.id+"/analytics", nil)
	var an map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &an)
	if an["sent"] != 1.0 || an["failed"] != 1.0 || an["skipped"] != 2.0 {
		t.Fatalf("analytics = %s", w.Body)
	}
	if w := modeDo(t, f.h, http.MethodGet, "/api/marketing/campaigns", nil); !strings.Contains(w.Body.String(), `"failed_count":1,"skipped_count":2,`) {
		t.Fatalf("list = %s", w.Body)
	}
	if a, err := f.pg.WhatsAppAllowance(f.ws); err != nil || a.Used != 1 {
		t.Fatalf("metered %d messages (err %v), want 1: a skip is never counted", a.Used, err)
	}

	// Resume with refused still unfixed and leaver out of the audience: the
	// leaver's skip is gone, refused keeps one row, Meta's second refusal of
	// metaErr counts the phone once.
	h.upsert(leaver, "Dev", "")

	// A resume that loses the claim (the campaign is done) deletes nothing.
	if w := modeDo(t, f.h, http.MethodPost, "/api/marketing/campaigns/"+h.id+"/resume", nil); w.Code != http.StatusConflict {
		t.Fatalf("resume of a done campaign = %d %s", w.Code, w.Body)
	}
	onlyStatus(t, h.rows()[leaver], marketing.SendSkipped)

	h.resume()
	rows = h.rows()
	onlyStatus(t, rows[refused], marketing.SendSkipped)
	onlyStatus(t, rows[leaver])
	onlyStatus(t, rows[metaErr], marketing.SendFailed, marketing.SendFailed)
	h.want(h.report(), 3, 1, 1, 1)

	// Fixed contact that Meta then refuses: a real attempt, so failed, and the
	// skip row is gone; metaErr goes out this time.
	h.upsert(refused, "Bina", "B1", "vip")
	failing.phone = refused
	h.resume()
	onlyStatus(t, h.rows()[refused], marketing.SendFailed)
	h.want(h.report(), 3, 2, 1, 0)

	// Meta accepts on the next resume: refused counts as sent only.
	failing.phone = ""
	h.resume()
	onlyStatus(t, h.rows()[refused], marketing.SendFailed, marketing.SendSent)
	if _, reached := componentsByRecipient(t, f.g)[refused]; !reached {
		t.Fatal("the fixed contact was not sent on resume")
	}
	r := h.report()
	h.want(r, 3, 3, 0, 0)
	if r.Campaign.SkippedCount != nil {
		t.Fatal("skipped_count present at 0")
	}
}

// The allowance gate counts only recipients the send will fill: two messages
// left and four contacts, two of whom will be skipped, is a send of two.
func TestCampaignQuotaGateIgnoresSkipsDB(t *testing.T) {
	f := newSendFixture(t)
	h := newSkipHarness(t, f, nil)
	h.upsert("919811100051", "Asha", "A1")
	h.upsert("919811100052", "Bina", "")
	h.upsert("919811100053", "Chetan", "C1")
	h.upsert("919811100054", "Dev", "")
	if err := f.pg.RecordWhatsAppSends(f.ws, bot.IncludedMonthlyMessages-2); err != nil {
		t.Fatal(err)
	}
	h.post("/send")
	h.want(h.report(), 4, 2, 0, 2)
	if a, err := f.pg.WhatsAppAllowance(f.ws); err != nil || a.Remaining() != 0 {
		t.Fatalf("remaining = %d (err %v), want 0", a.Remaining(), err)
	}

	// Resume gates the same way: nothing left to send, the skips need no message.
	h.resume()
	h.want(h.report(), 4, 2, 0, 2)
}
