package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
)

// Founder ruling 2026-12-10, DB-gated: the self-serve switch to Pets works only
// on a workspace with no Products-mode bot, product or order; any of them makes
// it 409 admin_switch_required with the vertical unchanged, and can_activate false.
func TestPetActivateRefusedWithProductsData(t *testing.T) {
	s, pg := knowledgeServer(t)
	seed := map[string]func(wsID string) error{
		"bot": func(wsID string) error {
			_, err := pg.SaveInWorkspace(bot.BotConfig{ID: "itest-act-" + wsID[:8], Name: "Shop", Model: "gemini-2.5-flash"}, wsID)
			return err
		},
		"product": func(wsID string) error {
			_, err := pg.SaveProductInWorkspace(wsID, bot.VerticalNone, bot.Product{Name: "Kurta", Price: "₹999", Active: true})
			return err
		},
		"order": func(wsID string) error {
			_, err := pg.CreateOrder(bot.Order{WorkspaceID: wsID, Source: "web", CustomerName: "Asha", CustomerPhone: "919820011111",
				Items:  []bot.OrderItem{{Name: "Kurta", Price: "₹999", AmountEach: 99900, Qty: 1, Kind: "product"}},
				Amount: 99900, Subtotal: 99900})
			return err
		},
	}
	for kind, add := range seed {
		ws := petWorkspace(t, pg, false)
		if err := add(ws); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		var st petStatusJSON
		w := petCall(s, ws, http.MethodGet, "/pet/status", nil)
		decodeInto(t, w, &st)
		if w.Code != http.StatusOK || st.CanActivate {
			t.Fatalf("%s: status = %d %+v, want can_activate false", kind, w.Code, st)
		}
		w = petCall(s, ws, http.MethodPost, "/pet/activate", nil)
		var body struct{ Error, Code string }
		decodeInto(t, w, &body)
		if w.Code != http.StatusConflict || body.Code != petCodeAdminSwitch || body.Error != petMsgAdminSwitch {
			t.Fatalf("%s: activate = %d %+v, want 409 %s with the owner-facing message", kind, w.Code, body, petCodeAdminSwitch)
		}
		if got, err := pg.GetWorkspace(ws); err != nil || got.Vertical != bot.VerticalNone {
			t.Fatalf("%s: vertical after refused activate = %q, %v", kind, got.Vertical, err)
		}
	}
}

// Pets-mode rows left on a Products workspace (an admin switched it back) do not
// block the self-serve switch: only Products data does.
func TestPetActivateIgnoresPetsData(t *testing.T) {
	s, pg := knowledgeServer(t)
	ws := petWorkspace(t, pg, false)
	if _, err := pg.SaveProductInWorkspace(ws, bot.VerticalPetShop, bot.Product{Name: "Kibble", Price: "₹499", Active: true}); err != nil {
		t.Fatal(err)
	}
	if has, err := pg.WorkspaceHasProductsData(context.Background(), ws); err != nil || has {
		t.Fatalf("WorkspaceHasProductsData = %v, %v", has, err)
	}
	if w := petCall(s, ws, http.MethodPost, "/pet/activate", nil); w.Code != http.StatusOK {
		t.Fatalf("activate = %d %s", w.Code, w.Body)
	}
}
