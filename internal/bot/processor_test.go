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

func (f *fakeCatalogue) ListProductsByWorkspace(wsID, _ string) ([]Product, error) {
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

func TestStaffNote(t *testing.T) {
	cases := []struct {
		name, note, msg, want string
	}{
		// A good note passes through untouched.
		{"good note", "Asking bulk price for 200 wedding cards", "bulk price?", "Asking bulk price for 200 wedding cards"},
		// The "223" bug: a bare number/quantity tells the owner nothing — quote
		// the customer instead.
		{"bare number", "223", "do you have 223 in stock?", `Customer said: "do you have 223 in stock?"`},
		{"number with punctuation", "2 x 23", "I want 2 packs of 23", `Customer said: "I want 2 packs of 23"`},
		// Too-short fragments fall back too.
		{"one word", "sarees", "price of cotton sarees?", `Customer said: "price of cotton sarees?"`},
		// Thin note + no customer text: keep whatever we have rather than lose it.
		{"thin note no msg", "223", "", "223"},
		{"empty note no msg", "", "", "New enquiry"},
	}
	for _, c := range cases {
		if got := staffNote(c.note, c.msg); got != c.want {
			t.Errorf("%s: staffNote(%q, %q) = %q, want %q", c.name, c.note, c.msg, got, c.want)
		}
	}
}
