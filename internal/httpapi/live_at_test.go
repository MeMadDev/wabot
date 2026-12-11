package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
)

// whatsAppPlanRow uses LiveAt: a WhatsApp trial past its end (still "active"
// until ProcessLapses runs) must not displace a live All-Access row.
func TestWhatsAppPlanRowEndedTrial(t *testing.T) {
	now := time.Now()
	paid := products.Entitlement{SKU: products.AllAccess, State: products.StateActive, Period: products.PeriodMonthly,
		CurrentPeriodEnd: now.Add(-time.Hour).Format(time.RFC3339)}
	ended := products.Entitlement{SKU: products.WhatsApp, State: products.StateActive, Period: products.PeriodTrial,
		CurrentPeriodEnd: now.Add(-time.Minute).Format(time.RFC3339)}
	running := ended
	running.CurrentPeriodEnd = now.Add(time.Hour).Format(time.RFC3339)
	if got, ok := whatsAppPlanRow([]products.Entitlement{paid, ended}, now); !ok || got.SKU != products.AllAccess {
		t.Fatalf("paid + ended trial picked %+v, want the All-Access row", got)
	}
	if got, ok := whatsAppPlanRow([]products.Entitlement{ended, paid}, now); !ok || got.SKU != products.AllAccess {
		t.Fatalf("ended trial + paid picked %+v, want the All-Access row", got)
	}
	if got, ok := whatsAppPlanRow([]products.Entitlement{paid, running}, now); !ok || got.SKU != products.WhatsApp {
		t.Fatalf("paid + running trial picked %+v, want the later live row", got)
	}
}

// GET /api/pet/status and the admin pet view report live=false for a pet_shop
// trial past its end before ProcessLapses flips the row; a running trial is live.
// LOCAL test Postgres only.
func TestPetLiveEndedTrialBeforeSweep(t *testing.T) {
	s, pg := knowledgeServer(t)
	az := newAdminAuthz(t)
	s.keyFunc = az.keyFunc
	s.processor = bot.NewProcessor(nil, nil, nil, nil, nil, nil, nil, nil, s.log)
	s.processor.SetSendQuota(pg)
	h := s.Router()
	admin := az.token(t, map[string]any{"role": "admin"})
	pool := petPool(t)

	for _, c := range []struct {
		name string
		end  string
		live bool
	}{
		{"ended", "now() - interval '1 minute'", false},
		{"running", "now() + interval '1 day'", true},
	} {
		shop := petWorkspace(t, pg, true)
		if err := pg.SetEntitlement(shop, products.Entitlement{SKU: products.PetShop, State: products.StateActive}); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(context.Background(), `update workspace_products set period=$2, current_period_end=`+c.end+`
			where workspace_id=$1 and sku=$3`, shop, products.PeriodTrial, string(products.PetShop)); err != nil {
			t.Fatal(err)
		}
		var st petStatusJSON
		w := petCall(s, shop, http.MethodGet, "/pet/status", nil)
		decodeInto(t, w, &st)
		if w.Code != http.StatusOK || st.Live != c.live || st.Entitlement != string(products.StateActive) || st.Period != products.PeriodTrial {
			t.Errorf("%s trial: status = %d %+v, want live=%v", c.name, w.Code, st, c.live)
		}
		rec := adminGet(t, h, "/api/admin/workspaces/"+shop+"/pet", admin)
		var view adminPetJSON
		decodeInto(t, rec, &view)
		if rec.Code != http.StatusOK || view.Live != c.live || view.WhatsAppPlanLive != c.live {
			t.Errorf("%s trial: admin view = %d live=%v plan_live=%v, want %v", c.name, rec.Code, view.Live, view.WhatsAppPlanLive, c.live)
		}
	}
}
