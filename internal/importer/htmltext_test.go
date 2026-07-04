package importer

import (
	"strings"
	"testing"
)

func TestHTMLToTextKeepsStructure(t *testing.T) {
	in := `<p>Crafted using <b>bio-fabrication</b>, designed for movement.</p>
<ul><li>Machine washable</li><li>Carbon neutral &amp; light</li></ul>
<p>Care: wipe &nbsp;clean.<br>Made in India &#8377;</p>`
	got, truncated := HTMLToText(in, descriptionCapRunes)
	if truncated {
		t.Fatalf("unexpected truncation")
	}
	for _, want := range []string{
		"Crafted using bio-fabrication, designed for movement.",
		"• Machine washable",
		"• Carbon neutral & light",
		"Made in India ₹",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "<") || strings.Contains(got, "&amp;") {
		t.Errorf("tags/entities left behind:\n%s", got)
	}
	// <br> and </p> became line breaks.
	if !strings.Contains(got, "wipe clean.\nMade in India") {
		t.Errorf("<br> did not become a newline:\n%s", got)
	}
}

func TestHTMLToTextCapIsRuneSafe(t *testing.T) {
	in := strings.Repeat("₹", 50) // 3 bytes per rune
	got, truncated := HTMLToText(in, 10)
	if !truncated {
		t.Fatal("expected truncation")
	}
	if r := []rune(got); len(r) != 10 {
		t.Fatalf("cap = %d runes, want 10", len(r))
	}
	if !strings.HasPrefix(got, "₹") {
		t.Fatalf("multi-byte rune split: %q", got)
	}
}

func TestHTMLToTextEmpty(t *testing.T) {
	if got, _ := HTMLToText("", 100); got != "" {
		t.Fatalf("empty in, got %q", got)
	}
	if got, _ := HTMLToText("<p>  </p>", 100); got != "" {
		t.Fatalf("whitespace-only in, got %q", got)
	}
}
