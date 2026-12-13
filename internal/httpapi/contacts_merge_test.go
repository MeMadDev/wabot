package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
)

// QA 2026-12-12 (ticket 0eaa0072): Customers → Add contact and Import CSV on an
// existing phone wiped its tags and attributes, and a "tags" column landed as an
// attribute. A save or import of an existing phone now merges, and never lowers
// or lifts consent. Driven through the real router, as the CRM calls it.

func contactsImport(t *testing.T, h http.Handler, csv string, consent bool) marketing.ImportResult {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "contacts.csv")
	_, _ = fw.Write([]byte(csv))
	if consent {
		_ = mw.WriteField("consent", "true")
	}
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/marketing/contacts/import", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("import = %d %s", w.Code, w.Body)
	}
	var res marketing.ImportResult
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func contactByPhone(t *testing.T, h http.Handler, phone string) marketing.Contact {
	t.Helper()
	var cs []marketing.Contact
	if err := json.Unmarshal(modeGet(t, h, "/api/marketing/contacts"), &cs); err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		if c.Phone == phone {
			return c
		}
	}
	t.Fatalf("contact %s not listed", phone)
	return marketing.Contact{}
}

func saveContactReq(t *testing.T, h http.Handler, body map[string]any) {
	t.Helper()
	if w := modeDo(t, h, http.MethodPost, "/api/marketing/contacts", body); w.Code != http.StatusOK {
		t.Fatalf("save %v = %d %s", body, w.Code, w.Body)
	}
}

func TestContactSaveAndImportMergeDB(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	h := modeRouter(s, owner)
	const kavya, meena, ravi, sita = "919822210001", "919822210002", "919822210003", "919822210004"
	seed := func(phone string, status marketing.OptInStatus, source string) {
		if _, err := pg.UpsertMarketingContact(ws.ID, bot.VerticalNone, marketing.Contact{Phone: phone, Name: "Seed " + phone[8:],
			OptInStatus: status, OptInSource: source,
			Tags: []string{"vip", "diwali"}, Attributes: map[string]string{"city": "Noida", "branch": "Sector 18"}}); err != nil {
			t.Fatal(err)
		}
	}
	seed(kavya, marketing.OptedIn, marketing.SourceManual)
	seed(meena, marketing.OptedIn, marketing.SourceManual)
	seed(ravi, marketing.OptedOut, marketing.SourceWhatsApp)
	seed(sita, marketing.OptInUnknown, marketing.SourceImport)

	// Add contact on an existing phone: name and "unknown" consent as the CRM's
	// modal sends them, plus one detail.
	saveContactReq(t, h, map[string]any{"phone": "98222 10002", "name": "Meena Hidden", "opt_in_status": "unknown",
		"attributes": map[string]string{"branch": "Indirapuram"}})
	m := contactByPhone(t, h, meena)
	if m.Name != "Meena Hidden" || !reflect.DeepEqual(m.Tags, []string{"vip", "diwali"}) ||
		!reflect.DeepEqual(m.Attributes, map[string]string{"city": "Noida", "branch": "Indirapuram"}) ||
		m.OptInStatus != marketing.OptedIn || m.OptInSource != marketing.SourceManual {
		t.Fatalf("add on existing = %+v", m)
	}
	// No name sent: the name stays.
	saveContactReq(t, h, map[string]any{"phone": meena})
	if m = contactByPhone(t, h, meena); m.Name != "Meena Hidden" || m.OptInStatus != marketing.OptedIn {
		t.Fatalf("empty save changed the contact: %+v", m)
	}
	// An explicit list replaces; an explicit [] clears.
	saveContactReq(t, h, map[string]any{"phone": meena, "tags": []string{"gold", " gold"}})
	if m = contactByPhone(t, h, meena); !reflect.DeepEqual(m.Tags, []string{"gold"}) {
		t.Fatalf("explicit tags = %q", m.Tags)
	}
	saveContactReq(t, h, map[string]any{"phone": meena, "tags": []string{}})
	if m = contactByPhone(t, h, meena); len(m.Tags) != 0 {
		t.Fatalf("explicit [] kept %q", m.Tags)
	}

	// Import the QA CSV: tags column adds, attributes merge, consent untouched.
	contactsImport(t, h, "phone,name,branch,tags\n"+
		kavya+",Kavya NoBranch,Indirapuram,\"bulk, vip\"\n"+
		ravi+",Ravi,,bulk\n", false)
	k := contactByPhone(t, h, kavya)
	if k.Name != "Kavya NoBranch" || !reflect.DeepEqual(k.Tags, []string{"vip", "diwali", "bulk"}) ||
		!reflect.DeepEqual(k.Attributes, map[string]string{"city": "Noida", "branch": "Indirapuram"}) ||
		k.OptInStatus != marketing.OptedIn || k.OptInSource != marketing.SourceManual {
		t.Fatalf("import on existing = %+v", k)
	}

	// A customer's STOP survives an explicit opt-in save and an attested import.
	saveContactReq(t, h, map[string]any{"phone": ravi, "opt_in_status": "opted_in"})
	contactsImport(t, h, "phone\n"+ravi+"\n"+sita+"\n"+kavya+"\n", true)
	if r := contactByPhone(t, h, ravi); r.OptInStatus != marketing.OptedOut || r.OptInSource != marketing.SourceWhatsApp ||
		!reflect.DeepEqual(r.Tags, []string{"vip", "diwali", "bulk"}) {
		t.Fatalf("opted-out contact = %+v", r)
	}
	// An attested import is the owner's explicit consent: unknown → opted_in.
	if c := contactByPhone(t, h, sita); c.OptInStatus != marketing.OptedIn || c.OptInSource != marketing.SourceImport {
		t.Fatalf("attested import = %+v", c)
	}
	// An attested import onto an opted_in contact changes nothing, not even the source.
	if c := contactByPhone(t, h, kavya); c.OptInStatus != marketing.OptedIn || c.OptInSource != marketing.SourceManual {
		t.Fatalf("attested import on opted_in = %+v", c)
	}
	// A null detail deletes that key, a blank one keeps it, also on a STOP-locked
	// contact, and the consent columns stay as they are.
	saveContactReq(t, h, map[string]any{"phone": ravi, "attributes": map[string]any{"city": nil, "branch": ""}})
	if r := contactByPhone(t, h, ravi); !reflect.DeepEqual(r.Attributes, map[string]string{"branch": "Sector 18"}) ||
		r.OptInStatus != marketing.OptedOut || r.OptInSource != marketing.SourceWhatsApp {
		t.Fatalf("erase on STOP contact = %+v", r)
	}
	saveContactReq(t, h, map[string]any{"phone": meena, "attributes": map[string]any{"branch": nil, "note": "new"}})
	if m = contactByPhone(t, h, meena); !reflect.DeepEqual(m.Attributes, map[string]string{"city": "Noida", "note": "new"}) {
		t.Fatalf("erase + set = %v", m.Attributes)
	}
	// An explicit opt-out by staff still applies.
	saveContactReq(t, h, map[string]any{"phone": kavya, "opt_in_status": "opted_out"})
	if c := contactByPhone(t, h, kavya); c.OptInStatus != marketing.OptedOut || c.OptInSource != marketing.SourceManual {
		t.Fatalf("staff opt-out = %+v", c)
	}

	// Pets mode uses the same route and store: the same merge applies.
	setMode(t, pg, ws.ID, bot.VerticalPetShop)
	const asha = "919822210005"
	if _, err := pg.UpsertMarketingContact(ws.ID, bot.VerticalPetShop, marketing.Contact{Phone: asha, Name: "Asha",
		OptInStatus: marketing.OptedIn, OptInSource: marketing.SourceManual, Tags: []string{"dog"}}); err != nil {
		t.Fatal(err)
	}
	saveContactReq(t, h, map[string]any{"phone": asha, "name": "Asha K", "opt_in_status": "unknown"})
	if a := contactByPhone(t, h, asha); a.Name != "Asha K" || !reflect.DeepEqual(a.Tags, []string{"dog"}) || a.OptInStatus != marketing.OptedIn {
		t.Fatalf("pets save = %+v", a)
	}
}

// An import never grows tags past MaxTags.
func TestContactImportTagCapDB(t *testing.T) {
	_, pg := knowledgeServer(t)
	ws, err := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	var many []string
	for i := 0; i < marketing.MaxTags; i++ {
		many = append(many, "t"+string(rune('a'+i)))
	}
	const phone = "919822210009"
	if _, err := pg.UpsertMarketingContact(ws.ID, bot.VerticalNone, marketing.Contact{Phone: phone, Tags: many,
		OptInStatus: marketing.OptInUnknown, OptInSource: marketing.SourceManual}); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.ImportMarketingContacts(ws.ID, bot.VerticalNone, []marketing.Contact{{Phone: phone,
		Tags: []string{"extra"}, OptInStatus: marketing.OptInUnknown, OptInSource: marketing.SourceImport}}); err != nil {
		t.Fatal(err)
	}
	cs, err := pg.ListMarketingContacts(ws.ID, bot.VerticalNone)
	if err != nil || len(cs) != 1 {
		t.Fatalf("list = %v %v", cs, err)
	}
	if !reflect.DeepEqual(cs[0].Tags, many) {
		t.Fatalf("tags after a full import = %q", cs[0].Tags)
	}
}

func attrCols(prefix string, n int) map[string]string {
	out := make(map[string]string, n)
	for i := 0; i < n; i++ {
		out[fmt.Sprintf("%s%02d", prefix, i)] = "v"
	}
	return out
}

func hasAllKeys(have, want map[string]string) bool {
	for k := range want {
		if _, ok := have[k]; !ok {
			return false
		}
	}
	return true
}

// Attributes never grow past MaxAttrPerRow: stored keys win and new keys fill
// only the slots left, on a save and on repeated imports.
func TestContactAttributeCapDB(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	h := modeRouter(s, owner)
	const saved, imported = "919822210011", "919822210012"
	stored := attrCols("s", 25)
	if _, err := pg.UpsertMarketingContact(ws.ID, bot.VerticalNone, marketing.Contact{Phone: saved, Attributes: stored,
		OptInStatus: marketing.OptedIn, OptInSource: marketing.SourceManual}); err != nil {
		t.Fatal(err)
	}
	sent := attrCols("n", 10)
	sent["s00"] = "changed"
	saveContactReq(t, h, map[string]any{"phone": saved, "attributes": sent})
	c := contactByPhone(t, h, saved)
	if len(c.Attributes) != marketing.MaxAttrPerRow || !hasAllKeys(c.Attributes, stored) || c.Attributes["s00"] != "changed" {
		t.Fatalf("save: %d keys, stored kept %v, s00=%q", len(c.Attributes), hasAllKeys(c.Attributes, stored), c.Attributes["s00"])
	}

	first := attrCols("a", 30)
	for _, prefix := range []string{"a", "b", "c"} {
		if _, err := pg.ImportMarketingContacts(ws.ID, bot.VerticalNone, []marketing.Contact{{Phone: imported,
			Attributes: attrCols(prefix, 30), OptInStatus: marketing.OptInUnknown, OptInSource: marketing.SourceImport}}); err != nil {
			t.Fatal(err)
		}
	}
	c = contactByPhone(t, h, imported)
	if len(c.Attributes) != marketing.MaxAttrPerRow || !hasAllKeys(c.Attributes, first) {
		t.Fatalf("3 imports x 30 columns: %d keys, first import kept %v", len(c.Attributes), hasAllKeys(c.Attributes, first))
	}
}
