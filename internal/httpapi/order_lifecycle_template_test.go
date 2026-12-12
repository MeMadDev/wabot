package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
)

// An automation saved before saveAutomation refused header and link variables
// is skipped at send (it would send an empty parameter on every order), and the
// list flags it so the owner can pick another template. A body-only template on
// the same workspace still sends, with its copy code at its real button index.
func TestOrderTemplateWithHeaderVariableSkippedDB(t *testing.T) {
	f := newSendFixture(t)
	headerID := seedTemplate(t, f.pg, f.ws, bot.VerticalNone, headerTpl(), marketing.TemplateApproved)
	plain := ownerTpl("order_ready_cb")
	plain.Buttons = []marketing.TemplateButton{
		{Type: marketing.ButtonURL, Text: "Shop", URL: "https://t.example/shop"},
		{Type: marketing.ButtonCopyCode, Text: "Copy", Code: "SAVE10"},
	}
	plainID := seedTemplate(t, f.pg, f.ws, bot.VerticalNone, plain, marketing.TemplateApproved)

	vars := []marketing.VariableBinding{{Kind: marketing.BindCustomerName}}
	stale := marketing.Automation{Event: marketing.EventOrderConfirmed, Enabled: true, TemplateID: headerID,
		Variables: append(vars, marketing.VariableBinding{Kind: marketing.BindOrderNumber})}
	good := marketing.Automation{Event: marketing.EventOrderShipped, Enabled: true, TemplateID: plainID, Variables: vars}
	for _, a := range []marketing.Automation{stale, good} {
		if err := f.pg.SaveMarketingAutomation(f.ws, a); err != nil {
			t.Fatal(err)
		}
	}
	order := bot.Order{ID: "11111111-2222-3333-4444-555555555555", WorkspaceID: f.ws,
		CustomerName: "Asha", CustomerPhone: "919811100021", Status: "confirmed"}

	f.s.sendOrderTemplate(context.Background(), f.ws, order, stale)
	if n := f.g.count(); n != 0 {
		t.Fatalf("%d Graph sends for a template with a header variable", n)
	}

	f.s.sendOrderTemplate(context.Background(), f.ws, order, good)
	got := componentsByRecipient(t, f.g)[order.CustomerPhone]
	want := `[{"parameters":[{"text":"Asha","type":"text"}],"type":"body"},` +
		`{"index":"1","parameters":[{"coupon_code":"SAVE10","type":"coupon_code"}],"sub_type":"copy_code","type":"button"}]`
	if got != want {
		t.Fatalf("body-only template components =\n%s\nwant\n%s", got, want)
	}

	w := modeDo(t, f.h, http.MethodGet, "/api/marketing/automations", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list = %d %s", w.Code, w.Body)
	}
	var list []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	flagged := map[string]bool{}
	for _, a := range list {
		if a["needs_new_template"] == true {
			flagged[a["event"].(string)] = true
		}
	}
	if len(flagged) != 1 || !flagged[marketing.EventOrderConfirmed] {
		t.Fatalf("needs_new_template on %v, want only %s", flagged, marketing.EventOrderConfirmed)
	}
	if strings.Contains(w.Body.String(), `"needs_new_template":false`) {
		t.Fatalf("needs_new_template:false on the wire: %s", w.Body)
	}
}
