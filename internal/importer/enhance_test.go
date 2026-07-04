package importer

import (
	"context"
	"errors"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
)

// fakeProvider returns a canned JSON payload (or error) — offline LLM stand-in.
type fakeProvider struct {
	json string
	err  error
}

func (f *fakeProvider) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return f.json, 0, f.err
}
func (f *fakeProvider) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	return f.json, 0, f.err
}

func TestEnhanceCatalogueAppliesAndRemaps(t *testing.T) {
	items := []ImportedProduct{
		{Name: "Haircut", Category: "services", Kind: "product"},
		{Name: "Tee", Category: "tees", Kind: "product"},
		{Name: "Another Tee", Category: "TEES", Kind: "product"},
	}
	p := &fakeProvider{json: `{"items":[
		{"i":0,"category":"Hair Services","kind":"service"},
		{"i":1,"category":"T-Shirts","kind":"product"},
		{"i":2,"category":"T-Shirts","kind":"product"}
	]}`}
	if err := enhanceCatalogue(context.Background(), p, items); err != nil {
		t.Fatalf("enhance: %v", err)
	}
	if items[0].Kind != "service" || items[0].Category != "Hair Services" {
		t.Fatalf("item 0 = %+v", items[0])
	}
	if items[1].Category != "T-Shirts" || items[2].Category != "T-Shirts" {
		t.Fatalf("categories = %q / %q", items[1].Category, items[2].Category)
	}
}

// Items beyond the call limit inherit the learned old→new category mapping.
func TestEnhanceCatalogueRemapsTail(t *testing.T) {
	items := make([]ImportedProduct, enhanceMaxItems+2)
	for i := range items {
		items[i] = ImportedProduct{Name: "P", Category: "tees", Kind: "product"}
	}
	p := &fakeProvider{json: `{"items":[{"i":0,"category":"T-Shirts","kind":"product"}]}`}
	if err := enhanceCatalogue(context.Background(), p, items); err != nil {
		t.Fatalf("enhance: %v", err)
	}
	if items[enhanceMaxItems+1].Category != "T-Shirts" {
		t.Fatalf("tail category = %q, want remapped", items[enhanceMaxItems+1].Category)
	}
}

// Bad output never corrupts the pipeline: invalid JSON/indices/kinds are
// rejected; nil provider is a clean no-op (the LLM-off path).
func TestEnhanceCatalogueDefensive(t *testing.T) {
	items := []ImportedProduct{{Name: "X", Category: "Orig", Kind: "product"}}

	if err := enhanceCatalogue(context.Background(), nil, items); err != nil {
		t.Fatalf("nil provider must no-op: %v", err)
	}

	if err := enhanceCatalogue(context.Background(), &fakeProvider{json: "not json"}, items); err == nil {
		t.Fatal("invalid JSON must surface an error (caller logs + ignores)")
	}
	if items[0].Category != "Orig" {
		t.Fatalf("category mutated on bad output: %q", items[0].Category)
	}

	p := &fakeProvider{json: `{"items":[
		{"i":99,"category":"Out Of Range","kind":"product"},
		{"i":0,"category":"","kind":"weapon"},
		{"i":0,"category":"This Category Name Is Way Way Way Too Long To Accept","kind":"product"}
	]}`}
	if err := enhanceCatalogue(context.Background(), p, items); err != nil {
		t.Fatalf("enhance: %v", err)
	}
	if items[0].Category != "Orig" || items[0].Kind != "product" {
		t.Fatalf("invalid entries applied: %+v", items[0])
	}

	if err := enhanceCatalogue(context.Background(), &fakeProvider{err: errors.New("boom")}, items); err == nil {
		t.Fatal("provider error must propagate for logging")
	}
}
