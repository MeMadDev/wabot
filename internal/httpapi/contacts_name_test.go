package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
)

// Ticket c76556c3: "name": null clears a contact's name; an omitted or "" name
// keeps it. Contract shared with the CRM.
func TestContactReqNameDecode(t *testing.T) {
	for body, want := range map[string]nullableString{
		`{"phone":"1"}`:                {},
		`{"phone":"1","name":""}`:      {},
		`{"phone":"1","name":"Meena"}`: {Value: "Meena"},
		`{"phone":"1","name":null}`:    {Null: true},
	} {
		var req contactReq
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		if req.Name != want {
			t.Errorf("%s: name = %+v, want %+v", body, req.Name, want)
		}
	}
	var req contactReq
	if err := json.Unmarshal([]byte(`{"name":7}`), &req); err == nil {
		t.Error("a number name decoded without an error")
	}
}

func TestContactClearNameDB(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	h := modeRouter(s, owner)
	const meena, ravi = "919822210021", "919822210022"
	seed := func(phone, name string, status marketing.OptInStatus, source string) {
		if _, err := pg.UpsertMarketingContact(ws.ID, bot.VerticalNone, marketing.Contact{Phone: phone, Name: name,
			OptInStatus: status, OptInSource: source, Tags: []string{"vip"},
			Attributes: map[string]string{"city": "Noida"}}); err != nil {
			t.Fatal(err)
		}
	}
	seed(meena, "Meena Wrong", marketing.OptedIn, marketing.SourceManual)
	seed(ravi, "Ravi Wrong", marketing.OptedOut, marketing.SourceWhatsApp)

	// ravi sent STOP: deleting him is refused, which is the lock this save must pass.
	if w := modeDo(t, h, http.MethodDelete, "/api/marketing/contacts/"+contactByPhone(t, h, ravi).ID, nil); w.Code != http.StatusConflict {
		t.Fatalf("delete STOP contact = %d, want 409", w.Code)
	}

	for _, tc := range []struct {
		phone  string
		status marketing.OptInStatus
		source string
	}{{meena, marketing.OptedIn, marketing.SourceManual}, {ravi, marketing.OptedOut, marketing.SourceWhatsApp}} {
		saveContactReq(t, h, map[string]any{"phone": tc.phone})
		saveContactReq(t, h, map[string]any{"phone": tc.phone, "name": ""})
		if c := contactByPhone(t, h, tc.phone); c.Name == "" {
			t.Fatalf("%s: an omitted or empty name cleared it", tc.phone)
		}
		// A clear sent with "unknown" consent, as an older client's modal sends it.
		saveContactReq(t, h, map[string]any{"phone": tc.phone, "name": nil, "opt_in_status": "unknown"})
		c := contactByPhone(t, h, tc.phone)
		if c.Name != "" || c.OptInStatus != tc.status || c.OptInSource != tc.source ||
			len(c.Tags) != 1 || c.Attributes["city"] != "Noida" {
			t.Fatalf("%s after name:null = %+v", tc.phone, c)
		}
		saveContactReq(t, h, map[string]any{"phone": tc.phone, "name": "Right Name"})
		if c := contactByPhone(t, h, tc.phone); c.Name != "Right Name" || c.OptInStatus != tc.status {
			t.Fatalf("%s rename after clear = %+v", tc.phone, c)
		}
	}
	// An import never clears a name, even with a blank name cell.
	contactsImport(t, h, "phone,name\n"+meena+",\n", false)
	if c := contactByPhone(t, h, meena); c.Name != "Right Name" {
		t.Fatalf("import with a blank name = %q", c.Name)
	}
}

// Ticket 7ac7a96e: a consent-looking column is saved as a detail and the import
// says so; it skips nothing and lifts nobody's consent.
func TestContactImportConsentColumnWarningDB(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	if _, err := pg.GetOrCreateWorkspace(owner); err != nil {
		t.Fatal(err)
	}
	h := modeRouter(s, owner)
	const asha = "919822210031"
	res := contactsImport(t, h, "phone,Opt-In Status,notes\n"+asha+",opted_in,x\n12,opted_in,y\n", false)
	if res.Added != 1 || res.Skipped != 1 || len(res.Warnings) != 2 ||
		res.Warnings[0] != marketing.ConsentColumnNotice("Opt-In Status", true) || !strings.Contains(res.Warnings[1], "row 3") {
		t.Fatalf("import = %+v", res)
	}
	c := contactByPhone(t, h, asha)
	if c.OptInStatus != marketing.OptInUnknown || c.Attributes["Opt-In Status"] != "opted_in" {
		t.Fatalf("contact = %+v", c)
	}
	if res = contactsImport(t, h, "phone,notes\n"+asha+",x\n", false); len(res.Warnings) != 0 || res.Skipped != 0 {
		t.Fatalf("import without a consent column = %+v", res)
	}
}

// customerName is the name GET /api/customers/{phone} shows.
func customerName(t *testing.T, h http.Handler, phone string) string {
	t.Helper()
	var p struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(modeGet(t, h, "/api/customers/"+phone), &p); err != nil {
		t.Fatal(err)
	}
	return p.Name
}

// D1: the owner's rename or clear on the contact is the name the customer page
// shows; an import only fills an empty profile name.
func TestContactSaveSetsProfileNameDB(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	if _, err := pg.GetOrCreateWorkspace(owner); err != nil {
		t.Fatal(err)
	}
	h := modeRouter(s, owner)
	const meena = "919822210091"
	saveContactReq(t, h, map[string]any{"phone": meena, "name": "Meena Wrong"})
	if n := customerName(t, h, meena); n != "Meena Wrong" {
		t.Fatalf("new contact: customer name = %q", n)
	}
	saveContactReq(t, h, map[string]any{"phone": "+91 98222 10091", "name": "Meena Right"})
	if n := customerName(t, h, meena); n != "Meena Right" {
		t.Fatalf("rename: customer name = %q", n)
	}
	saveContactReq(t, h, map[string]any{"phone": meena})
	if n := customerName(t, h, meena); n != "Meena Right" {
		t.Fatalf("save without a name: customer name = %q", n)
	}
	contactsImport(t, h, "phone,name\n"+meena+",Bulk Name\n", false)
	if n := customerName(t, h, meena); n != "Meena Right" {
		t.Fatalf("import overwrote the customer name: %q", n)
	}
	saveContactReq(t, h, map[string]any{"phone": meena, "name": nil})
	if n := customerName(t, h, meena); n != "" {
		t.Fatalf("clear: customer name = %q", n)
	}
	if c := contactByPhone(t, h, meena); c.Name != "" {
		t.Fatalf("clear: contact name = %q", c.Name)
	}
}

func lookupContacts(t *testing.T, h http.Handler, phone string) []marketing.Contact {
	t.Helper()
	var cs []marketing.Contact
	raw := modeGet(t, h, "/api/marketing/contacts?phone="+url.QueryEscape(phone))
	if err := json.Unmarshal(raw, &cs); err != nil || cs == nil {
		t.Fatalf("lookup %q = %s (%v)", phone, raw, err)
	}
	return cs
}

// GET /api/marketing/contacts?phone= finds the mode's contact by exact
// normalized phone, in the list's shape; never by the last 10 digits.
func TestContactLookupByPhoneDB(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	h := modeRouter(s, owner)
	const kavya, foreign, asha = "919822210081", "449822210082", "919822210083"
	saveContactReq(t, h, map[string]any{"phone": kavya, "name": "Kavya", "tags": []string{"vip"}})
	if _, err := pg.UpsertMarketingContact(ws.ID, bot.VerticalNone, marketing.Contact{Phone: foreign, Name: "UK",
		OptInStatus: marketing.OptInUnknown, OptInSource: marketing.SourceManual}); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.UpsertMarketingContact(ws.ID, bot.VerticalPetShop, marketing.Contact{Phone: asha, Name: "Asha",
		OptInStatus: marketing.OptInUnknown, OptInSource: marketing.SourceManual}); err != nil {
		t.Fatal(err)
	}
	want := contactByPhone(t, h, kavya)
	for _, spelling := range []string{kavya, "+91 98222-10081", "9822210081"} {
		if got := lookupContacts(t, h, spelling); len(got) != 1 || !reflect.DeepEqual(got[0], want) {
			t.Fatalf("lookup %q = %+v, want %+v", spelling, got, want)
		}
	}
	for _, miss := range []string{"9822210082", "12", "", asha} {
		if got := lookupContacts(t, h, miss); len(got) != 0 {
			t.Fatalf("lookup %q = %+v, want none", miss, got)
		}
	}
	if got := lookupContacts(t, h, foreign); len(got) != 1 || got[0].Name != "UK" {
		t.Fatalf("lookup foreign = %+v", got)
	}
	var all []marketing.Contact
	if err := json.Unmarshal(modeGet(t, h, "/api/marketing/contacts"), &all); err != nil || len(all) != 2 {
		t.Fatalf("list without ?phone = %d contacts (%v)", len(all), err)
	}
	// A STOP in this mode reads opted_out in the lookup as in the list.
	if _, err := pg.RecordModeOptOut(context.Background(), ws.ID, bot.VerticalNone, kavya, ""); err != nil {
		t.Fatal(err)
	}
	if got := lookupContacts(t, h, kavya); len(got) != 1 || got[0].OptInStatus != marketing.OptedOut ||
		!reflect.DeepEqual(got[0], contactByPhone(t, h, kavya)) {
		t.Fatalf("lookup after STOP = %+v", got)
	}
	setMode(t, pg, ws.ID, bot.VerticalPetShop)
	if got := lookupContacts(t, h, asha); len(got) != 1 || got[0].Name != "Asha" {
		t.Fatalf("pets lookup = %+v", got)
	}
	if got := lookupContacts(t, h, kavya); len(got) != 0 {
		t.Fatalf("pets mode found a products contact: %+v", got)
	}
}

// D2: new details an existing contact cannot take (it already has the cap) are
// reported, not silently dropped.
func TestContactImportFullDetailsNoticeDB(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	h := modeRouter(s, owner)
	const full, room = "919822210101", "919822210102"
	for phone, n := range map[string]int{full: marketing.MaxAttrPerRow, room: marketing.MaxAttrPerRow - 1} {
		if _, err := pg.UpsertMarketingContact(ws.ID, bot.VerticalNone, marketing.Contact{Phone: phone, Attributes: attrCols("s", n),
			OptInStatus: marketing.OptInUnknown, OptInSource: marketing.SourceManual}); err != nil {
			t.Fatal(err)
		}
	}
	res := contactsImport(t, h, "phone,s00,new1,new2\n"+full+",x,a,b\n"+room+",x,a,b\n919822210103,x,a,b\n", false)
	if want := []string{marketing.FullNotice(2, 3)}; !reflect.DeepEqual(res.Warnings, want) || res.Skipped != 0 || res.Added != 1 {
		t.Fatalf("import = %+v, want warnings %q", res, want)
	}
	if c := contactByPhone(t, h, room); c.Attributes["new1"] != "a" || len(c.Attributes) != marketing.MaxAttrPerRow {
		t.Fatalf("contact with one free slot = %v", c.Attributes)
	}
	if res = contactsImport(t, h, "phone,s00\n"+full+",y\n", false); len(res.Warnings) != 0 {
		t.Fatalf("update of a stored key = %+v", res)
	}
}

// New keys onto stored ones fill the free slots in byte order (Go's
// sort.Strings), whatever the database's collation: "B1" and "Z1" sort before
// "a1" in bytes, after it in a linguistic collation.
func TestContactAttributeCutIsByteOrderDB(t *testing.T) {
	_, pg := knowledgeServer(t)
	ws, err := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	const phone = "919822210111"
	if _, err := pg.UpsertMarketingContact(ws.ID, bot.VerticalNone, marketing.Contact{Phone: phone,
		Attributes: attrCols("s", marketing.MaxAttrPerRow-2), OptInStatus: marketing.OptInUnknown,
		OptInSource: marketing.SourceManual}); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.ImportMarketingContacts(ws.ID, bot.VerticalNone, []marketing.Contact{{Phone: phone,
		Attributes:  map[string]string{"a1": "v", "B1": "v", "Z1": "v"},
		OptInStatus: marketing.OptInUnknown, OptInSource: marketing.SourceImport}}); err != nil {
		t.Fatal(err)
	}
	cs, err := pg.ListMarketingContacts(ws.ID, bot.VerticalNone)
	if err != nil || len(cs) != 1 {
		t.Fatalf("list = %v %v", cs, err)
	}
	if a := cs[0].Attributes; a["B1"] != "v" || a["Z1"] != "v" || a["a1"] != "" {
		t.Fatalf("kept new keys B1=%q Z1=%q a1=%q, want B1 and Z1", a["B1"], a["Z1"], a["a1"])
	}
}
