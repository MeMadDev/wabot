package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/importer"
	"github.com/memaddev/wabot/internal/storage"
)

// Money mapping is deterministic ParseMoney, currency comes only from an explicit
// ₹, and the re-import key falls back BuyURL → slug → raw name. Each case rides
// in a batch with a priced anchor so the ND2 junk guard never zeroes it; the case
// row is asserted at rows[0].
func TestMapGeneratedProducts(t *testing.T) {
	cases := []struct {
		name       string
		in         bot.Product
		wantPaise  int64
		wantCurr   string
		wantWarn   bool
		wantSource string
	}{
		{"rupee symbol", bot.Product{Name: "Kurti", Price: "₹950"}, 95000, "INR", false, "kurti"},
		{"mrp prefix no symbol", bot.Product{Name: "Saree", Price: "MRP 2,499"}, 249900, "", false, "saree"},
		{"unparseable price", bot.Product{Name: "Ring", Price: "Call for price"}, 0, "", true, "ring"},
		{"empty price", bot.Product{Name: "Diya", Price: ""}, 0, "", false, "diya"},
		{"buy url wins as key", bot.Product{Name: "Mug", Price: "₹120", BuyURL: "https://x.example/p/mug"}, 12000, "INR", false, "https://x.example/p/mug"},
		{"non latin name keeps itself as key", bot.Product{Name: "साड़ी", Price: "₹500"}, 50000, "INR", false, "साड़ी"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := mapGeneratedProducts([]bot.Product{tc.in, {Name: "Anchor", Price: "₹1"}})
			if len(rows) != 2 {
				t.Fatalf("rows = %d", len(rows))
			}
			r := rows[0]
			if r.PricePaise != tc.wantPaise {
				t.Errorf("paise = %d, want %d", r.PricePaise, tc.wantPaise)
			}
			if r.Currency != tc.wantCurr {
				t.Errorf("currency = %q, want %q", r.Currency, tc.wantCurr)
			}
			hasWarn := false
			for _, w := range r.Warnings {
				hasWarn = hasWarn || w.Code == importer.WarnPrice
			}
			if hasWarn != tc.wantWarn {
				t.Errorf("price warning = %v, want %v (%+v)", hasWarn, tc.wantWarn, r.Warnings)
			}
			if r.SourceID != tc.wantSource {
				t.Errorf("source id = %q, want %q", r.SourceID, tc.wantSource)
			}
		})
	}

	if rows := mapGeneratedProducts([]bot.Product{{Name: "  "}, {Name: ""}}); len(rows) != 0 {
		t.Errorf("empty-name rows survived: %d", len(rows))
	}
	// A priced row with an http (non-https) image: the image is dropped, the row stays.
	if rows := mapGeneratedProducts([]bot.Product{{Name: "X", Price: "₹5", ImageURL: "http://x.example/a.jpg"}}); len(rows) != 1 || len(rows[0].ImageURLs) != 0 {
		t.Errorf("non-https image kept or row lost: %+v", rows)
	}
}

// ND1 (MAJOR, live-caught): an LLM commonly emits the SAME buy_url (the homepage)
// for every product. Without a per-batch uniqueness check, all rows share one
// provenance key and UpsertImportedProduct collapses them to ONE catalogue row —
// products silently lost while the job still reports the full imported count.
// Every row must keep a DISTINCT SourceID.
func TestMapGeneratedProductsDedupesSourceID(t *testing.T) {
	const n = 24
	in := make([]bot.Product, n)
	for i := range in {
		in[i] = bot.Product{Name: fmt.Sprintf("Product %d", i), Price: "₹100",
			BuyURL: "https://store.example"} // one shared homepage URL for all
	}
	rows := mapGeneratedProducts(in)
	if len(rows) != n {
		t.Fatalf("rows = %d, want %d", len(rows), n)
	}
	seen := make(map[string]bool, n)
	for _, r := range rows {
		if r.SourceID == "" {
			t.Fatalf("empty source id: %+v", r)
		}
		if seen[r.SourceID] {
			t.Fatalf("duplicate source id %q — rows would collapse on upsert", r.SourceID)
		}
		seen[r.SourceID] = true
	}
	if len(seen) != n {
		t.Fatalf("distinct source ids = %d, want %d", len(seen), n)
	}
}

// ND2: a content site (a blog) yields nav/section links as "products" — every row
// priceless with no product buy_url. Offer nothing rather than junk; any single
// price or real buy_url means offer normally.
func TestMapGeneratedProductsJunkGuard(t *testing.T) {
	junk := mapGeneratedProducts([]bot.Product{
		{Name: "Popular Posts"}, {Name: "About Us"}, {Name: "Contact"},
	})
	if junk != nil {
		t.Fatalf("priceless, buy-url-less batch offered as products: %+v", junk)
	}
	// A single genuine price rescues the batch (all rows offered).
	withPrice := mapGeneratedProducts([]bot.Product{
		{Name: "Popular Posts"}, {Name: "Real Item", Price: "₹499"},
	})
	if len(withPrice) != 2 {
		t.Fatalf("one price should offer the whole batch, got %d rows", len(withPrice))
	}
	// A real product buy_url is also a commerce signal (even without a price).
	withBuy := mapGeneratedProducts([]bot.Product{
		{Name: "Nav"}, {Name: "Item", BuyURL: "https://shop.example/p/item"},
	})
	if len(withBuy) != 2 {
		t.Fatalf("a buy url should offer the whole batch, got %d rows", len(withBuy))
	}
}

// Security nit: an unparseable price surfaced in the WarnPrice message must be
// sanitized (no `<`/`>` breakout) for parity with the sanitized name/category.
func TestMapGeneratedProductsSanitizesPriceWarning(t *testing.T) {
	rows := mapGeneratedProducts([]bot.Product{
		{Name: "Evil", Price: "</script><b>call for price</b>"}, // no digits → WarnPrice
		{Name: "Anchor", Price: "₹1"},
	})
	var msg string
	for _, w := range rows[0].Warnings {
		if w.Code == importer.WarnPrice {
			msg = w.Message
		}
	}
	if msg == "" {
		t.Fatalf("no price warning on the unparseable row: %+v", rows[0].Warnings)
	}
	if strings.ContainsAny(msg, "<>") {
		t.Errorf("price warning kept markup: %q", msg)
	}
}

// The logo guard: an image URL shared by 3+ rows is the store logo scraped onto
// every product (live-confirmed) and is dropped from all of them; 2 rows sharing
// a photo is legitimate and kept. (Rows carry a price so the ND2 guard keeps them.)
func TestMapGeneratedProductsLogoGuard(t *testing.T) {
	logo := "https://x.example/logo.png"
	rows := mapGeneratedProducts([]bot.Product{
		{Name: "A", Price: "₹1", ImageURL: logo},
		{Name: "B", Price: "₹1", ImageURL: logo},
		{Name: "C", Price: "₹1", ImageURL: logo},
		{Name: "D", Price: "₹1", ImageURL: "https://x.example/d.jpg"},
	})
	for _, r := range rows[:3] {
		if len(r.ImageURLs) != 0 {
			t.Errorf("%s kept the logo: %v", r.Name, r.ImageURLs)
		}
	}
	if len(rows[3].ImageURLs) != 1 {
		t.Errorf("distinct image dropped: %v", rows[3].ImageURLs)
	}

	pair := mapGeneratedProducts([]bot.Product{
		{Name: "A", Price: "₹1", ImageURL: "https://x.example/shared.jpg"},
		{Name: "B", Price: "₹1", ImageURL: "https://x.example/shared.jpg"},
	})
	for _, r := range pair {
		if len(r.ImageURLs) != 1 {
			t.Errorf("%s: an image shared by only 2 rows must be kept: %v", r.Name, r.ImageURLs)
		}
	}
}

// The FROZEN /api/bots/generate contract: the config marshals flat with NO
// products key, and found products surface only as the found_products pointer at
// the seeded import-review job (names capped at 5).
func TestGenerateRespContract(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := &Server{importsvc: importer.New(newScanJobStore(), storage.Disabled{}, nil, log), log: log}

	cfg := bot.BotConfig{Name: "Shop Bot", SystemPrompt: "p", Products: []bot.Product{
		{Name: "P1", Price: "₹100"}, {Name: "P2", Price: "₹200"}, {Name: "P3", Price: "₹300"},
		{Name: "P4", Price: "₹400"}, {Name: "P5", Price: "₹500"}, {Name: "P6", Price: "₹600"},
	}}
	resp := s.buildGenerateResp("ws1", "https://shop.example", cfg)

	if resp.Products != nil {
		t.Fatal("products still on the config")
	}
	if resp.FoundProducts == nil {
		t.Fatal("found_products missing")
	}
	if resp.FoundProducts.JobID == "" || resp.FoundProducts.Count != 6 {
		t.Errorf("found_products = %+v", resp.FoundProducts)
	}
	if len(resp.FoundProducts.Names) != 5 || resp.FoundProducts.Names[0] != "P1" {
		t.Errorf("names = %v, want the first 5", resp.FoundProducts.Names)
	}

	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	out := string(b)
	if strings.Contains(out, `"products"`) {
		t.Errorf("response JSON carries a products key: %s", out)
	}
	for _, key := range []string{`"found_products"`, `"job_id"`, `"count"`, `"names"`, `"name"`, `"system_prompt"`} {
		if !strings.Contains(out, key) {
			t.Errorf("response JSON missing %s: %s", key, out)
		}
	}
}

// Generation still works when the offer can't be made: file mode (no import
// service) and no-workspace requests return the plain config — no products key,
// no found_products, no error.
func TestGenerateRespWithoutImportPath(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := bot.BotConfig{Name: "B", Products: []bot.Product{{Name: "P", Price: "₹1"}}}

	for name, s := range map[string]*Server{
		"no import service": {log: log},
		"no workspace":      {importsvc: importer.New(newScanJobStore(), storage.Disabled{}, nil, log), log: log},
	} {
		wsID := "ws1"
		if name == "no workspace" {
			wsID = ""
		}
		resp := s.buildGenerateResp(wsID, "u", cfg)
		if resp.FoundProducts != nil || resp.Products != nil {
			t.Errorf("%s: resp = %+v", name, resp)
		}
		b, _ := json.Marshal(resp)
		if strings.Contains(string(b), `"products"`) || strings.Contains(string(b), `"found_products"`) {
			t.Errorf("%s: unexpected keys in %s", name, b)
		}
	}
}

// QA blocker D1 regression: a products array on PUT /api/bots/{id} must be inert
// — the old seed-on-save REPLACED the whole workspace catalogue silently.
func TestSaveBotProductsInert(t *testing.T) {
	f := &fakeStore{}
	reg, err := bot.LoadRegistry(f)
	if err != nil {
		t.Fatalf("LoadRegistry: %v", err)
	}
	s := &Server{store: f, registry: reg, log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	body := `{"name":"Bot A","products":[{"name":"Hijack","price":"₹1"}]}`
	w := httptest.NewRecorder()
	s.saveBot(w, reqWithParams("PUT", map[string]string{"id": "a1"}, "wsA", body))
	if w.Code != 200 {
		t.Fatalf("saveBot = %d, want 200 (%s)", w.Code, w.Body.String())
	}
	if !f.saveCalled {
		t.Error("bot config was not saved")
	}
	if f.productWriteCalled {
		t.Error("saveBot wrote the catalogue — products on a save request must be inert")
	}
}
