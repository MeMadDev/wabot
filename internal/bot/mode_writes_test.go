package bot

import (
	"context"
	"errors"
	"testing"

	"github.com/memaddev/wabot/internal/importer"
)

// Mode separation (S2a review fixes), DB-gated: a write keyed on something
// unique per workspace (bot id, connector key, import source key) never lands
// on the other mode's row, and never reports success when it wrote nothing.

// A bot save conflicting on an id held by another mode or another workspace is
// ErrBotIDTaken; the held bot is left exactly as it was.
func TestModeSaveBotRefusesOtherModeOrWorkspace(t *testing.T) {
	s := knowledgeTestStore(t)
	ws, held := knowledgeWorkspace(t, s, "held")
	other, _ := knowledgeWorkspace(t, s, "other")

	for _, c := range []struct {
		name string
		cfg  BotConfig
		ws   string
	}{
		{"other mode, same workspace", BotConfig{ID: held, Name: "Pets squat", SystemPrompt: "y", Vertical: VerticalPetShop, PhoneNumberID: "pn-squat-1"}, ws},
		{"other workspace", BotConfig{ID: held, Name: "Foreign squat", SystemPrompt: "y", PhoneNumberID: "pn-squat-2"}, other},
	} {
		if _, err := s.SaveInWorkspace(c.cfg, c.ws); !errors.Is(err, ErrBotIDTaken) {
			t.Errorf("%s: err = %v, want ErrBotIDTaken", c.name, err)
		}
	}
	got, err := s.GetInWorkspace(held, ws)
	if err != nil || got.Name != "held" || got.Vertical != VerticalNone || got.PhoneNumberID != "" {
		t.Fatalf("held bot changed: %+v %v", got, err)
	}
	// The owner's own same-mode save still updates.
	got.Name = "held renamed"
	if _, err := s.SaveInWorkspace(got, ws); err != nil {
		t.Fatalf("own update: %v", err)
	}
}

// A connector product whose external key already lives in the other mode is
// ErrProductInOtherMode, never an update of (or the id of) that row.
func TestModeExternalUpsertCrossMode(t *testing.T) {
	s := knowledgeTestStore(t)
	ws, _ := knowledgeWorkspace(t, s, "ext")
	woo := Product{Name: "Kurta", Price: "₹999", Active: true, ExternalSource: "woocommerce", ExternalID: "42"}
	first, err := s.SaveProductInWorkspace(ws, VerticalNone, woo)
	if err != nil {
		t.Fatal(err)
	}
	hijack := woo
	hijack.Price = "₹1"
	if p, err := s.SaveProductInWorkspace(ws, VerticalPetShop, hijack); !errors.Is(err, ErrProductInOtherMode) || p.ID != 0 {
		t.Fatalf("Pets upsert onto the Products row: id=%d err=%v", p.ID, err)
	}
	// A re-sync in the owning mode still updates in place.
	again, err := s.SaveProductInWorkspace(ws, VerticalNone, woo)
	if err != nil || again.ID != first.ID {
		t.Fatalf("same-mode re-sync: id=%d (want %d) err=%v", again.ID, first.ID, err)
	}
	list, _ := s.ListProductsByWorkspace(ws, VerticalNone)
	if len(list) != 1 || list[0].Price != "₹999" {
		t.Fatalf("Products catalogue = %+v", list)
	}
	if pets, _ := s.ListProductsByWorkspace(ws, VerticalPetShop); len(pets) != 0 {
		t.Fatalf("Pets catalogue = %+v, want empty", pets)
	}
}

// Importing the same source product in both modes: the second mode gets
// ErrInOtherMode and the first mode's row is untouched. A job writes into the
// mode it was started in, even if the owner switched mode before confirming.
func TestModeImportInBothModes(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := knowledgeWorkspace(t, s, "imp")
	job := func() string {
		t.Helper()
		j, err := s.CreateImportJob(ws, importer.Job{Source: importer.PlatformShopify, Status: importer.StatusPending})
		if err != nil {
			t.Fatal(err)
		}
		return j.ID
	}
	row := importer.ImportedProduct{Name: "Shirt", PricePaise: 49900, SourceID: "s1"}

	genJob := job()
	if err := s.UpsertImportedProduct(ws, genJob, importer.PlatformShopify, row); err != nil {
		t.Fatal(err)
	}
	if err := s.SetWorkspaceVertical(ctx, ws, VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	petJob := job()
	cheap := row
	cheap.PricePaise = 100
	if err := s.UpsertImportedProduct(ws, petJob, importer.PlatformShopify, cheap); !errors.Is(err, importer.ErrInOtherMode) {
		t.Fatalf("same source row imported in Pets: err = %v, want ErrInOtherMode", err)
	}
	if list, _ := s.ListProductsByWorkspace(ws, VerticalNone); len(list) != 1 || list[0].Price != importer.FormatINR(49900) {
		t.Fatalf("Products catalogue after the Pets import = %+v", list)
	}

	// The Pets job is confirmed after the owner switched back to Products: its
	// rows still land in Pets.
	if err := s.SetWorkspaceVertical(ctx, ws, VerticalNone); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertImportedProduct(ws, petJob, importer.PlatformShopify, importer.ImportedProduct{Name: "Collar", PricePaise: 19900, SourceID: "s2"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertImportedProduct(ws, petJob, importer.PlatformShopify, importer.ImportedProduct{Name: "Leash", PricePaise: 29900}); err != nil {
		t.Fatal(err)
	}
	pets, _ := s.ListProductsByWorkspace(ws, VerticalPetShop)
	if len(pets) != 2 {
		t.Fatalf("Pets catalogue = %+v, want Collar + Leash", pets)
	}
	if list, _ := s.ListProductsByWorkspace(ws, VerticalNone); len(list) != 1 {
		t.Fatalf("Products catalogue = %+v, want only Shirt", list)
	}
}
