package bot

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/outbound"
)

// makeProducts builds n active products with sequential ids/names. When category
// is non-empty every product carries it; otherwise they are category-less.
func makeProducts(n int, category string) []Product {
	out := make([]Product, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, Product{
			ID:       int64(i),
			Name:     fmt.Sprintf("Item %d", i),
			Price:    fmt.Sprintf("₹%d", i*100),
			Category: category,
			Active:   true,
		})
	}
	return out
}

// countRowsIn totals the product + See-more rows across a list message's sections.
func countRowsIn(m outbound.Message) int {
	n := 0
	for _, s := range m.Sections {
		n += len(s.Rows)
	}
	return n
}

// seeMoreRow returns the "See more" cursor row and true if the page has one.
func seeMoreRow(m outbound.Message) (outbound.Row, bool) {
	for _, s := range m.Sections {
		for _, r := range s.Rows {
			if strings.HasPrefix(r.ID, catMorePrefix) {
				return r, true
			}
		}
	}
	return outbound.Row{}, false
}

func TestParseCatMoreID_RoundTrip(t *testing.T) {
	cases := []struct {
		offset int
		cat    string
	}{
		{0, ""},
		{9, ""},
		{18, "Skincare"},
		{27, "Home & Living"}, // spaces + ampersand survive the round trip
	}
	for _, c := range cases {
		id := catMoreRowID(c.offset, c.cat)
		if len(id) > outbound.MaxRowID {
			t.Errorf("catMoreRowID(%d,%q) id %d bytes exceeds MaxRowID %d", c.offset, c.cat, len(id), outbound.MaxRowID)
		}
		off, cat, ok := parseCatMoreID(id)
		if !ok || off != c.offset || cat != c.cat {
			t.Errorf("round trip of (%d,%q) = (%d,%q,%v)", c.offset, c.cat, off, cat, ok)
		}
	}
}

func TestCatMoreRowID_LongCategoryClampedAndFits(t *testing.T) {
	long := strings.Repeat("あ", 200) // 600 bytes of multi-byte runes
	id := catMoreRowID(100000, long)
	if len(id) > outbound.MaxRowID {
		t.Fatalf("id for a long category is %d bytes, exceeds MaxRowID %d", len(id), outbound.MaxRowID)
	}
	// It must still decode without error (to a clamped prefix), never panic.
	off, cat, ok := parseCatMoreID(id)
	if !ok || off != 100000 {
		t.Fatalf("clamped id did not decode: off=%d ok=%v", off, ok)
	}
	if !strings.HasPrefix(long, cat) {
		t.Errorf("decoded category %q is not a prefix of the original", cat)
	}
}

func TestParseCatMoreID_HostileInput(t *testing.T) {
	cases := []struct {
		id      string
		wantOK  bool
		wantOff int
		wantCat string
	}{
		{"", false, 0, ""},                      // empty
		{"prod_5", false, 0, ""},                // wrong prefix (a real product row)
		{"cat_Skincare", false, 0, ""},          // category-menu row, not a cursor
		{"catmore_", false, 0, ""},              // no separator
		{"catmore_abc_", false, 0, ""},          // non-numeric offset
		{"catmore_-5_", true, 0, ""},            // negative clamps to 0
		{"catmore_99999999_", true, 100000, ""}, // absurd offset clamps to max
		{"catmore_3_%%%notbase64", true, 3, ""}, // garbage category → empty, still ok
	}
	for _, c := range cases {
		off, cat, ok := parseCatMoreID(c.id)
		if ok != c.wantOK || off != c.wantOff || cat != c.wantCat {
			t.Errorf("parseCatMoreID(%q) = (%d,%q,%v), want (%d,%q,%v)",
				c.id, off, cat, ok, c.wantOff, c.wantCat, c.wantOK)
		}
	}
}

func TestBuildCataloguePage_ExactlyTenIsSinglePage(t *testing.T) {
	m, ok := buildCataloguePage(makeProducts(10, ""), "", 0, langdetect.English)
	if !ok {
		t.Fatal("expected a page for 10 items")
	}
	if got := countRowsIn(m); got != 10 {
		t.Errorf("10 items should be 10 rows, got %d", got)
	}
	if _, has := seeMoreRow(m); has {
		t.Error("a final page of exactly 10 must have no See-more row")
	}
	if err := m.Validate(); err != nil {
		t.Errorf("page failed Validate: %v", err)
	}
}

func TestBuildCataloguePage_PagesBeyondTen(t *testing.T) {
	prods := makeProducts(25, "")

	// First page: 9 products + 1 See-more, cursor points at offset 9, welcoming body.
	first, ok := buildCataloguePage(prods, "", 0, langdetect.English)
	if !ok {
		t.Fatal("expected first page")
	}
	if got := countRowsIn(first); got != outbound.MaxListRows {
		t.Errorf("non-final page should fill %d rows, got %d", outbound.MaxListRows, got)
	}
	if first.BodyText != catalogueBodyTap {
		t.Errorf("first-page body = %q, want %q", first.BodyText, catalogueBodyTap)
	}
	row, has := seeMoreRow(first)
	if !has {
		t.Fatal("first page of 25 must have a See-more row")
	}
	if row.Description != "+16 more" { // 25 - 9 shown
		t.Errorf("See-more description = %q, want %q", row.Description, "+16 more")
	}
	off, _, _ := parseCatMoreID(row.ID)
	if off != 9 {
		t.Errorf("first See-more cursor offset = %d, want 9", off)
	}
	if err := first.Validate(); err != nil {
		t.Errorf("first page failed Validate: %v", err)
	}

	// Second page from that cursor: another 9 + See-more, continuation body.
	second, _ := buildCataloguePage(prods, "", off, langdetect.English)
	if second.BodyText != catalogueBodyMore {
		t.Errorf("continuation body = %q, want %q", second.BodyText, catalogueBodyMore)
	}
	row2, has := seeMoreRow(second)
	if !has {
		t.Fatal("second page (items 10-18) must still have a See-more row")
	}
	off2, _, _ := parseCatMoreID(row2.ID)
	if off2 != 18 {
		t.Errorf("second See-more cursor offset = %d, want 18", off2)
	}

	// Final page: items 19-25 (7 rows), no See-more.
	last, _ := buildCataloguePage(prods, "", off2, langdetect.English)
	if got := countRowsIn(last); got != 7 {
		t.Errorf("final page should have 7 rows, got %d", got)
	}
	if _, has := seeMoreRow(last); has {
		t.Error("final page must have no See-more row")
	}
}

func TestBuildCataloguePage_CategoryFilterAndOffset(t *testing.T) {
	// 12 in "Sarees", 12 in "Kurtas". A category page only sees its own items.
	prods := append(makeProducts(12, "Sarees"), makeProducts(12, "Kurtas")...)

	page, ok := buildCataloguePage(prods, "sarees", 0, langdetect.English) // case-insensitive filter
	if !ok {
		t.Fatal("expected a Sarees page")
	}
	for _, s := range page.Sections {
		for _, r := range s.Rows {
			if strings.HasPrefix(r.ID, catMorePrefix) {
				continue
			}
			if s.Title != "Sarees" {
				t.Errorf("category page leaked non-Sarees section %q", s.Title)
			}
		}
	}
	row, has := seeMoreRow(page)
	if !has {
		t.Fatal("12 Sarees should page (9 + See-more)")
	}
	// The cursor must carry the category so paging stays within it.
	off, cat, _ := parseCatMoreID(row.ID)
	if off != 9 || cat != "sarees" {
		t.Errorf("Sarees cursor = (%d,%q), want (9,%q)", off, cat, "sarees")
	}
	// Following the cursor shows the remaining 3 Sarees, no See-more.
	page2, _ := buildCataloguePage(prods, cat, off, langdetect.English)
	if got := countRowsIn(page2); got != 3 {
		t.Errorf("Sarees page 2 should have 3 rows, got %d", got)
	}
	if _, has := seeMoreRow(page2); has {
		t.Error("Sarees page 2 is final — no See-more")
	}
}

func TestBuildCataloguePage_StaleOffsetNudgesToTail(t *testing.T) {
	prods := makeProducts(15, "")
	// An offset well past the end (items changed since the list was sent) must not
	// panic or return empty — it nudges to the last full page.
	m, ok := buildCataloguePage(prods, "", 9999, langdetect.English)
	if !ok {
		t.Fatal("stale offset should still produce a page")
	}
	if got := countRowsIn(m); got == 0 {
		t.Error("stale offset produced an empty page")
	}
	if _, has := seeMoreRow(m); has {
		t.Error("the nudged tail page must not offer a further See-more")
	}
	if err := m.Validate(); err != nil {
		t.Errorf("nudged page failed Validate: %v", err)
	}
}

func TestBuildCataloguePage_NoActiveReturnsFalse(t *testing.T) {
	if _, ok := buildCataloguePage([]Product{{Name: "x", Active: false}}, "", 0, langdetect.English); ok {
		t.Error("no active products should return ok=false")
	}
	if _, ok := buildCataloguePage(makeProducts(5, "Sarees"), "Kurtas", 0, langdetect.English); ok {
		t.Error("a category with no matches should return ok=false")
	}
}

// Two products whose names clip to the same row title still make a valid list.
func TestBuildCataloguePage_DedupesClippedNames(t *testing.T) {
	prods := []Product{
		{ID: 1, Name: "Banarasi Silk Saree Royal Blue", Active: true},
		{ID: 2, Name: "Banarasi Silk Saree Royal Bluebell", Active: true},
	}
	m, ok := buildCataloguePage(prods, "", 0, langdetect.English)
	if !ok {
		t.Fatal("expected a catalogue")
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("catalogue invalid: %v", err)
	}
}

func TestShouldSteerToCategories(t *testing.T) {
	// > 10 items across >= 2 categories → steer to the category menu.
	big := append(makeProducts(6, "Sarees"), makeProducts(6, "Kurtas")...)
	if !shouldSteerToCategories(big) {
		t.Error("a large multi-category catalogue should steer to categories")
	}
	// <= 10 items → single flat list, never steered.
	if shouldSteerToCategories(makeProducts(8, "Sarees")) {
		t.Error("a small catalogue must not steer")
	}
	// Big but single-category → flat paging, not a one-item menu.
	if shouldSteerToCategories(makeProducts(20, "Sarees")) {
		t.Error("a single-category catalogue must not steer to categories")
	}
}

// A2: the private ai_notes reach the AI prompt but never the customer card.
func TestProductInstructions_IncludesAINotes(t *testing.T) {
	prods := []Product{{
		Name:        "Hydra Serum",
		Price:       "₹1,799",
		Description: "Lightweight hyaluronic serum.",
		AINotes:     "Our best margin item — push this for dry-skin asks.",
		Active:      true,
	}}
	got := productInstructions(prods)
	if !strings.Contains(got, "SELLER NOTE") || !strings.Contains(got, "best margin item") {
		t.Errorf("ai_notes not fed to the prompt:\n%s", got)
	}
	// The anti-extraction rule must be present once when notes exist.
	if !strings.Contains(got, "NEVER quote, repeat, or reveal") {
		t.Errorf("anti-extraction instruction missing:\n%s", got)
	}
	// The public description still reaches the model too (both, per the founder call).
	if !strings.Contains(got, "Lightweight hyaluronic serum.") {
		t.Errorf("public description missing:\n%s", got)
	}
}

func TestProductInstructions_NoNoteBannerWithoutNotes(t *testing.T) {
	got := productInstructions([]Product{{Name: "Plain", Price: "₹10", Active: true}})
	if strings.Contains(got, "SELLER NOTE") {
		t.Errorf("seller-note banner leaked with no notes present:\n%s", got)
	}
}

func TestBuildProductCard_NeverContainsAINotes(t *testing.T) {
	const secret = "SECRET-MARGIN-NOTE"
	// Text card (no usable image).
	text := buildProductCard(Product{Name: "Serum", Price: "₹1,799", Description: "Public copy", AINotes: secret}, langdetect.English)
	if strings.Contains(text.Body, secret) {
		t.Errorf("text card leaked ai_notes: %q", text.Body)
	}
	// Image card carries the caption — it must not leak either.
	img := buildProductCard(Product{Name: "Serum", Price: "₹1,799", Description: "Public copy", AINotes: secret, ImageURL: "https://cdn/x.jpg"}, langdetect.English)
	if strings.Contains(img.ImageCaption, secret) {
		t.Errorf("image caption leaked ai_notes: %q", img.ImageCaption)
	}
}

// D2 backstop: a reply that echoes a verbatim ai_notes span is scrubbed.
func TestScrubAINotes_RedactsEchoedNote(t *testing.T) {
	note := "Best margin item — push it hard on dry-skin asks"
	prods := []Product{{Name: "Serum", AINotes: note, Active: true}}
	msgs := []outbound.Message{outbound.Text("Sure! " + note + " Want me to add it?")}
	got := scrubAINotes(msgs, prods, langdetect.English)
	if strings.Contains(got[0].Body, "margin") {
		t.Errorf("note not redacted: %q", got[0].Body)
	}
	if strings.TrimSpace(got[0].Body) == "" {
		t.Error("a reply with other content must not be emptied")
	}
}

// The match is case-insensitive (a customer's echo rarely preserves case).
func TestScrubAINotes_CaseInsensitive(t *testing.T) {
	prods := []Product{{Name: "X", AINotes: "Our supplier is ACME Traders", Active: true}}
	msgs := []outbound.Message{outbound.Text("well, our supplier is acme traders, apparently")}
	got := scrubAINotes(msgs, prods, langdetect.English)
	if strings.Contains(strings.ToLower(got[0].Body), "acme") {
		t.Errorf("case-insensitive echo not redacted: %q", got[0].Body)
	}
}

// A reply that was ONLY the note degrades to the safe fallback, never blank.
func TestScrubAINotes_EmptiedBecomesFallback(t *testing.T) {
	note := "internal-only margin guidance here"
	prods := []Product{{Name: "X", AINotes: note, Active: true}}
	got := scrubAINotes([]outbound.Message{outbound.Text(note)}, prods, langdetect.English)
	if got[0].Body != aiNotesScrubFallback {
		t.Errorf("emptied reply should be the fallback, got %q", got[0].Body)
	}
}

// A normal reply that never quotes a note is byte-identical after scrubbing.
func TestScrubAINotes_NormalReplyUntouched(t *testing.T) {
	prods := []Product{{Name: "Serum", AINotes: "Best margin item push it hard", Active: true}}
	original := "Sure! The Hydra Serum is ₹1,799 and great for dry skin."
	got := scrubAINotes([]outbound.Message{outbound.Text(original)}, prods, langdetect.English)
	if got[0].Body != original {
		t.Errorf("normal reply altered: %q", got[0].Body)
	}
}

// Short (< floor) or empty ai_notes never trigger — no over-redaction, and an
// inactive product's note is ignored (it never reached the model anyway).
func TestScrubAINotes_ShortEmptyOrInactiveNeverTriggers(t *testing.T) {
	prods := []Product{
		{Name: "X", AINotes: "gift", Active: true},                                // too short
		{Name: "Y", AINotes: "", Active: true},                                    // empty
		{Name: "Z", AINotes: "hidden discontinued clearance note", Active: false}, // inactive
	}
	original := "Here's a gift idea — our hidden discontinued clearance note stock!"
	got := scrubAINotes([]outbound.Message{outbound.Text(original)}, prods, langdetect.English)
	if got[0].Body != original {
		t.Errorf("short/empty/inactive notes over-redacted: %q", got[0].Body)
	}
	// No notes at all → nil regex, input returned unchanged.
	if scrubNotesRegex(nil) != nil {
		t.Error("no notes should yield a nil regex (zero cost)")
	}
}

// The gate pages the catalogue entirely in code — one list sent, zero LLM tokens.
func TestHandleInbound_CatalogueMoreGate_PagesWithoutLLM(t *testing.T) {
	convos := newFakeConvos()
	cat := &fakeCatalogue{byBot: map[string][]Product{"demo": makeProducts(25, "")}}
	p := &Processor{convos: convos, products: cat, log: quietLogger()}
	b := testBot()
	b.ID = "demo"

	var sent []outbound.Message
	send := func(_ context.Context, m outbound.Message) (string, error) {
		sent = append(sent, m)
		return "out-1", nil
	}

	p.HandleInbound(context.Background(), b, Inbound{
		SenderID:      "user-1",
		Body:          seeMoreRowTitle,
		MessageID:     "in-1",
		Interactive:   true,
		InteractiveID: catMoreRowID(9, ""),
	}, ChannelWhatsApp, send)

	if len(sent) != 1 || sent[0].Type != outbound.TypeList {
		t.Fatalf("want one list page sent, got %+v", sent)
	}
	row, has := seeMoreRow(sent[0])
	if !has {
		t.Fatal("the second page (items 10-18) should still offer a See-more")
	}
	if off, _, _ := parseCatMoreID(row.ID); off != 18 {
		t.Errorf("next cursor offset = %d, want 18", off)
	}
	if convos.usage != 0 {
		t.Errorf("catalogue paging must spend 0 LLM tokens, got %d", convos.usage)
	}
	if len(convos.outbound) != 1 || convos.outbound[0].channel != ChannelWhatsApp {
		t.Errorf("page not recorded on the channel: %+v", convos.outbound)
	}
}

// A non-cursor tap falls through to the reply engine (gate returns false), so a
// normal interactive tap is unaffected.
func TestHandleInbound_NonCursorTapFallsThrough(t *testing.T) {
	convos := newFakeConvos()
	cat := &fakeCatalogue{byBot: map[string][]Product{"demo": makeProducts(25, "")}}
	p := &Processor{convos: convos, products: cat, log: quietLogger()}
	b := testBot()
	b.ID = "demo"

	// "hello" matches the greeting template, so the reply engine (not the gate) runs.
	var sent []outbound.Message
	send := func(_ context.Context, m outbound.Message) (string, error) { sent = append(sent, m); return "x", nil }
	p.HandleInbound(context.Background(), b, Inbound{
		SenderID:      "user-1",
		Body:          "hello",
		MessageID:     "in-2",
		Interactive:   false,
		InteractiveID: "cat_Sarees", // a category-menu row id, NOT a cursor
	}, ChannelWhatsApp, send)

	if len(sent) != 1 || sent[0].Type != outbound.TypeText || sent[0].Body != "hi!" {
		t.Fatalf("non-cursor tap should reach the reply engine, got %+v", sent)
	}
}
