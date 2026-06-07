package bot

import "testing"

// fakeCatalogue records which source the processor queried so we can assert the
// workspace catalogue is preferred over the legacy bot-scoped one (Phase F.5).
type fakeCatalogue struct {
	byBot       map[string][]Product
	byWorkspace map[string][]Product
	lastBotCall string
	lastWSCall  string
}

func (f *fakeCatalogue) ListProducts(botID string) ([]Product, error) {
	f.lastBotCall = botID
	return f.byBot[botID], nil
}

func (f *fakeCatalogue) ListProductsByWorkspace(wsID string) ([]Product, error) {
	f.lastWSCall = wsID
	return f.byWorkspace[wsID], nil
}

func TestLoadCatalogue_PrefersWorkspace(t *testing.T) {
	cat := &fakeCatalogue{
		byBot:       map[string][]Product{"indian-blocks-print": {{Name: "old-bot-row", Active: true}}},
		byWorkspace: map[string][]Product{"ws-1": {{Name: "shared-row", Active: true}}},
	}
	p := &Processor{products: cat}

	// A bot with a workspace reads the shared catalogue, never the bot-scoped one.
	b := &Bot{ID: "indian-blocks-print", WorkspaceID: "ws-1"}
	got := p.loadCatalogue(b)
	if len(got) != 1 || got[0].Name != "shared-row" {
		t.Fatalf("expected workspace catalogue, got %+v", got)
	}
	if cat.lastWSCall != "ws-1" {
		t.Errorf("expected workspace query for ws-1, got %q", cat.lastWSCall)
	}
	if cat.lastBotCall != "" {
		t.Errorf("workspace bot must not hit the bot-scoped query, got %q", cat.lastBotCall)
	}
}

func TestLoadCatalogue_FallsBackToBotScoped(t *testing.T) {
	cat := &fakeCatalogue{
		byBot: map[string][]Product{"demo": {{Name: "bot-row", Active: true}}},
	}
	p := &Processor{products: cat}

	// A workspace-less bot (file/dev mode) falls back to the bot-scoped query.
	got := p.loadCatalogue(&Bot{ID: "demo"})
	if len(got) != 1 || got[0].Name != "bot-row" {
		t.Fatalf("expected bot-scoped catalogue, got %+v", got)
	}
	if cat.lastBotCall != "demo" {
		t.Errorf("expected bot-scoped query for demo, got %q", cat.lastBotCall)
	}
}

func TestLoadCatalogue_NilProducts(t *testing.T) {
	p := &Processor{}
	if got := p.loadCatalogue(&Bot{ID: "x", WorkspaceID: "ws-1"}); got != nil {
		t.Errorf("expected nil when no product store, got %+v", got)
	}
}
