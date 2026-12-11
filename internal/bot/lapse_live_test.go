package bot

import (
	"context"
	"slices"
	"testing"

	"github.com/memaddev/wabot/internal/products"
)

// A free trial stops being live at its current_period_end, not when the hourly
// ProcessLapses next runs. Paid terms keep their state-only meaning (an active
// monthly row past its end stays live until the sweep moves it to past_due
// grace), and the stored state the CRM shows is untouched until the sweep.
func TestTrialLiveUntilPeriodEndOnly(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()

	cases := []struct {
		name, sku, state, period, end string // end: SQL expression for current_period_end
		live                          bool
		stateAfterSweep               string
	}{
		{"pet trial ended", "pet_shop", "active", "trial", "now() - interval '2 hours'", false, "canceled"},
		{"whatsapp trial ended", "whatsapp", "active", "trial", "now() - interval '1 minute'", false, "canceled"},
		{"pet trial running", "pet_shop", "active", "trial", "now() + interval '2 days'", true, "active"},
		{"trial with no end", "pet_shop", "active", "trial", "null", true, "active"},
		{"monthly ended, before sweep", "whatsapp", "active", "monthly", "now() - interval '2 hours'", true, "past_due"},
		{"monthly in grace", "whatsapp", "past_due", "monthly", "now() - interval '2 days'", true, "past_due"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ws, botID := knowledgeWorkspace(t, s, "lapse")
			if _, err := s.pool.Exec(ctx, `update bots set phone_number_id=$2 where id=$1`, botID, "pn-lapse-"+ws[:8]); err != nil {
				t.Fatal(err)
			}
			if _, err := s.pool.Exec(ctx,
				`insert into workspace_products (workspace_id, sku, state, period, current_period_end)
				 values ($1,$2,$3,$4,`+c.end+`)`, ws, c.sku, c.state, c.period); err != nil {
				t.Fatal(err)
			}

			a, err := s.WhatsAppAllowance(ws)
			if err != nil {
				t.Fatal(err)
			}
			entitled, err := s.EntitledTo(ws, products.WhatsApp)
			if err != nil {
				t.Fatal(err)
			}
			ids, err := s.UnlivenedConnectedBots()
			if err != nil {
				t.Fatal(err)
			}
			unlivened := slices.Contains(ids, botID)
			if a.Live != c.live || entitled != c.live || unlivened == c.live {
				t.Errorf("allowance.Live=%v EntitledTo=%v unlivened=%v, want live=%v", a.Live, entitled, unlivened, c.live)
			}

			if got := entitlementOf(t, s, ws, products.SKU(c.sku)); string(got.State) != c.state {
				t.Errorf("stored state before the sweep = %q, want %q (display must not change)", got.State, c.state)
			}
			if err := s.ProcessLapses(7); err != nil {
				t.Fatal(err)
			}
			if got := entitlementOf(t, s, ws, products.SKU(c.sku)); string(got.State) != c.stateAfterSweep {
				t.Errorf("state after the sweep = %q, want %q", got.State, c.stateAfterSweep)
			}
		})
	}
}
