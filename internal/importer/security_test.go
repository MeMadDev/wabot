package importer

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"strings"
	"testing"
)

// Permanent regressions for the two S1 audit blockers (image decode bomb +
// stored XSS via imported name/category/labels) and the shared-budget hardening.
// All offline; the reconciled replacement for the throwaway audit proofs.

// craftPNGHeader builds a valid PNG signature + IHDR chunk that ADVERTISES
// w×h without any pixel data — image.DecodeConfig reads the dimensions from the
// header alone, so this lets us prove the pixel-bomb guard rejects huge
// dimensions WITHOUT allocating gigabytes in the test itself.
func craftPNGHeader(w, h uint32) []byte {
	var b bytes.Buffer
	b.Write([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 6 // colour type RGBA
	// compression/filter/interlace already zero
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(ihdr)))
	crc := crc32.NewIEEE()
	crc.Write([]byte("IHDR"))
	crc.Write(ihdr)
	var c [4]byte
	binary.BigEndian.PutUint32(c[:], crc.Sum32())
	b.Write(length[:])
	b.WriteString("IHDR")
	b.Write(ihdr)
	b.Write(c[:])
	return b.Bytes()
}

// BLOCKER 1: a tiny file advertising enormous dimensions must be REJECTED at the
// header, before image.Decode allocates W*H*4 bytes (the decompression bomb that
// would OOM the shared Render instance and take the live bot down).
func TestReencodeRejectsPixelBomb(t *testing.T) {
	bomb := craftPNGHeader(50000, 50000) // ~10 GB decoded — must never be decoded
	if len(bomb) >= maxImageBytes {
		t.Fatalf("crafted header (%d bytes) should be tiny, well under the byte cap", len(bomb))
	}
	_, _, err := reencodeImage(bomb)
	if err == nil {
		t.Fatal("pixel bomb accepted — no dimension guard")
	}
	if !strings.Contains(err.Error(), "exceed") {
		t.Fatalf("expected a dimensions-exceed rejection, got %v", err)
	}
}

// A header exactly at the pixel cap boundary: just over is rejected; a normal
// product photo is accepted.
func TestReencodePixelCapBoundary(t *testing.T) {
	// 5001×5001 ≈ 25.01 MP > 25 MP cap → rejected (header-only, no allocation).
	if _, _, err := reencodeImage(craftPNGHeader(5001, 5001)); err == nil {
		t.Fatal("image just over the pixel cap was accepted")
	}
	// A real 800×600 JPEG is well under the cap and re-encodes fine.
	if _, _, err := reencodeImage(testJPEG(t, 800, 600)); err != nil {
		t.Fatalf("a normal product photo was rejected: %v", err)
	}
}

// BLOCKER 2: imported name / category / variant labels must be HTML-neutralized
// on BOTH source paths so a "</script>…" value cannot break out of the
// storefront JSON-LD. (The web-side JSON-LD escaping is a separate frontend fix;
// this closes the chain at ingest.)
func TestImportedTextHasNoMarkup_Shopify(t *testing.T) {
	sp := shopifyProduct{
		ID:          1,
		Title:       `</script><img src=x onerror=alert(document.domain)>Kurti`,
		ProductType: `<b>Ethnic</b>`,
		BodyHTML:    `desc</script foo <script>alert(1)</script>`,
		Tags:        json.RawMessage(`[]`),
		Variants: []shopifyVariant{
			{Option1: strPtr(`Red</script>`), Price: "199.00", Available: true},
		},
		Options: []shopifyOption{{Name: `Colour<svg>`, Position: 1, Values: []string{"Red"}}},
	}
	p := normalizeShopify("https://shop.example", sp)
	assertNoAngleBrackets(t, "shopify", p)
	if p.Name == "" {
		t.Error("name emptied entirely — should keep its non-markup text")
	}
}

func TestImportedTextHasNoMarkup_CSV(t *testing.T) {
	// Image Src carries markup on the product row and a javascript: scheme on a
	// second image row — both must be neutralized at ingest (LOW-1). CSV cells with
	// angle brackets are unquoted-safe (only comma/quote/newline are CSV-special).
	csv := `Handle,Title,Body (HTML),Type,Option1 Name,Option1 Value,Variant Price,Image Src,Image Position
x,"</script><script>alert(1)</script>Saree","a</script b",<i>Ethnic</i>,Colour</script>,Red<svg>,199.00,https://cdn/x.jpg<script>,1
x,,,,,,,javascript:alert(1),2
`
	prods, _, err := ParseShopifyCSV([]byte(csv))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	assertNoAngleBrackets(t, "csv", prods[0])
	// The javascript: image is dropped entirely (bad scheme → sanitizeURL "").
	for _, u := range prods[0].ImageURLs {
		if strings.HasPrefix(strings.ToLower(u), "javascript:") {
			t.Errorf("javascript: image src reached the catalogue: %q", u)
		}
	}
}

// The handle-fallback bypass: when the Title is MARKUP-ONLY it sanitizes to
// empty and Name falls back to the Handle column — which is ALSO untrusted CSV
// source text. A hostile handle must not smuggle raw <> / </script into Name.
func TestImportedNameHandleFallbackSanitized_CSV(t *testing.T) {
	// (1) The auditor's exact live chain: markup-only title (<svg/> → empty) →
	// Name falls back to the hostile handle. All-markup handle → safely empty,
	// and critically NO angle brackets / </script survive.
	// (2) A handle that also carries text proves content is preserved while the
	// markup is stripped (a nameless product is safe but text is nicer).
	csv := `Handle,Title,Variant Price
"</script><img src=x onerror=alert(document.domain)>","<svg/>",199.00
"kurti</script><script>alert(1)</script>","<b></b>",249.00
`
	prods, _, err := ParseShopifyCSV([]byte(csv))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(prods) != 2 {
		t.Fatalf("products = %d, want 2", len(prods))
	}
	for _, p := range prods {
		if strings.ContainsAny(p.Name, "<>") {
			t.Errorf("handle fallback leaked an angle bracket into Name: %q", p.Name)
		}
		if strings.Contains(strings.ToLower(p.Name), "</script") {
			t.Errorf("handle fallback leaked </script into Name: %q", p.Name)
		}
	}
	if prods[1].Name != "kurti alert(1)" {
		t.Errorf("text content not preserved through the handle fallback: %q", prods[1].Name)
	}
}

func assertNoAngleBrackets(t *testing.T, path string, p ImportedProduct) {
	t.Helper()
	fields := map[string]string{
		"name": p.Name, "category": p.Category,
		"description": p.Description, "variant group": p.Variants.Name,
	}
	for _, o := range p.Variants.Options {
		fields["variant label "+o.Label] = o.Label
	}
	for _, u := range p.ImageURLs { // image src reaches the storefront/admin too
		fields["image "+u] = u
	}
	for name, val := range fields {
		if strings.ContainsAny(val, "<>") {
			t.Errorf("[%s] %s still contains an angle bracket: %q", path, name, val)
		}
		// The exact JSON-LD breakout token must be gone.
		if strings.Contains(strings.ToLower(val), "</script") {
			t.Errorf("[%s] %s still contains </script: %q", path, name, val)
		}
	}
}

// MEDIUM: fetch and import must draw from ONE shared per-job byte budget, not a
// fresh 300 MB per phase. Consumption in one phase is visible to the next, and a
// terminal drop resets it for the next job.
func TestSharedByteBudgetAcrossPhases(t *testing.T) {
	svc := New(newMemStore(), nil, nil, discardLogger())

	b1 := svc.budgetFor("ws")
	b1.take(1000)
	b2 := svc.budgetFor("ws") // the import phase gets the SAME object the fetch used
	if b1 != b2 {
		t.Fatal("fetch and import received different budgets — not shared per job")
	}
	if b2.remaining() != jobByteCap-1000 {
		t.Fatalf("shared consumption not visible: remaining %d", b2.remaining())
	}
	// setBudget for a NEW job resets it (abandoned-preview budget replaced).
	svc.setBudget("ws")
	if svc.budgetFor("ws").remaining() != jobByteCap {
		t.Fatal("setBudget did not give the new job a fresh full budget")
	}
	// Terminal drop clears the entry; the next getBudget creates a fresh one.
	svc.dropBudget("ws")
	svc.mu.Lock()
	_, present := svc.budgets["ws"]
	svc.mu.Unlock()
	if present {
		t.Fatal("dropBudget left the budget in the map (leak)")
	}
}

func strPtr(s string) *string { return &s }
