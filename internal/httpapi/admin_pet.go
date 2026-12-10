package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/trial"
)

// The admin pilot view of one pet shop (PET_API.md "Admin"): can this shop send
// receipts, and what did it do in the last week. Read-only; the checks are the
// ones the bill path applies (planReceipt / receiptBlocked), minus the
// per-customer ones.

// adminPetHealthDays is the pilot health window, in IST days including today.
const adminPetHealthDays = 7

type adminPetCountsJSON struct {
	Customers       int `json:"customers"`
	Pets            int `json:"pets"`
	ConsentsYes     int `json:"consents_yes"`
	ConsentsStopped int `json:"consents_stopped"`
}

type adminPetWeekJSON struct {
	Since                  string         `json:"since"` // first IST day of the window, YYYY-MM-DD
	Bills                  int            `json:"bills"`
	TotalPaise             int64          `json:"total_paise"`
	Total                  string         `json:"total"`
	ReceiptsSent           int            `json:"receipts_sent"`
	ReceiptsOnTheWay       int            `json:"receipts_on_the_way"`
	ReceiptsFailed         int            `json:"receipts_failed"`
	ReceiptsFailedByReason map[string]int `json:"receipts_failed_by_reason"`
	ReceiptsNotNeeded      int            `json:"receipts_not_needed"`
	adminPetCountsJSON
}

type adminPetJSON struct {
	WorkspaceID string `json:"workspace_id"`
	Vertical    string `json:"vertical"`
	PetTools    string `json:"pet_tools"` // "" (none) | test | active | past_due | canceled
	Period      string `json:"period"`    // "trial" on a free-trial entitlement (running or ended), else ""
	EndsAt      string `json:"ends_at"`   // the trial's end (RFC3339), "" unless Period is "trial"
	// OpenRequest is the owner's open free-trial request, null when none.
	OpenRequest       *trialRequestJSON `json:"open_request"`
	Granted           bool              `json:"granted"`
	Live              bool              `json:"live"`
	WhatsAppPlanLive  bool              `json:"whatsapp_plan_live"`
	WhatsAppConnected bool              `json:"whatsapp_connected"`
	// ReceiptTemplate is the receipt feature's review state (petshop.Feature*).
	ReceiptTemplate string `json:"receipt_template"`
	TemplateSynced  bool   `json:"template_synced"` // read from Meta on this call
	ShopNameSet     bool   `json:"shop_name_set"`
	ReceiptsReady   bool   `json:"receipts_ready"`
	// Blockers are receipt reason codes (petshop.ReceiptSkip*, plus
	// scheduler.ReasonVerticalOff), in the order the owner should fix them.
	Blockers  []string           `json:"blockers"`
	Last7Days adminPetWeekJSON   `json:"last_7_days"`
	Totals    adminPetCountsJSON `json:"totals"`
}

func toAdminPetCounts(c bot.PetPilotCounts) adminPetCountsJSON {
	return adminPetCountsJSON{Customers: c.Customers, Pets: c.Pets,
		ConsentsYes: c.RemindersYes, ConsentsStopped: c.RemindersStopped}
}

// GET /api/admin/workspaces/{wsID}/pet — receipt readiness + 7-day health of one
// workspace's pet shop. A workspace not in pet mode answers 200 with vertical ""
// and zeros; an unknown workspace 404.
func (s *Server) adminWorkspacePet(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.petStore()
	if !ok {
		petErr(w, http.StatusServiceUnavailable, petCodeUnavailable, "the pet shop view requires Postgres")
		return
	}
	wsID := chi.URLParam(r, "wsID")
	since := petshop.DayStart(time.Now()).AddDate(0, 0, -(adminPetHealthDays - 1))
	rd, err := s.petReadiness(r.Context(), ps, wsID, since)
	if errors.Is(err, bot.ErrNotFound) {
		petErr(w, http.StatusNotFound, petCodeNotFound, "workspace not found")
		return
	}
	if err != nil {
		s.petInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rd.view(wsID, since))
}

// adminPetReadiness is everything the admin pet view reads for one workspace.
type adminPetReadiness struct {
	pilot       bot.PetPilot
	ent         products.Entitlement
	openRequest *trialRequestJSON
	planSkip    string // the WhatsApp plan's receipt skip reason, "" when live
	connected   bool
	synced      bool
	features    map[string]string
	receiptKey  string
	day         bot.CounterDay
}

// petReadiness reads the workspace's pilot counts, pet entitlement, open trial
// request, WhatsApp plan + connection, template pack and the window's bills.
// bot.ErrNotFound for an unknown workspace.
func (s *Server) petReadiness(ctx context.Context, ps petStore, wsID string, since time.Time) (adminPetReadiness, error) {
	var rd adminPetReadiness
	var err error
	if rd.pilot, err = ps.PetPilotSummary(ctx, wsID, since); err != nil {
		return rd, err
	}
	if rd.ent, err = petEntitlement(ps, wsID); err != nil {
		return rd, err
	}
	req, found, err := ps.LatestTrialRequest(ctx, wsID, string(products.PetShop))
	if err != nil {
		return rd, err
	}
	if found && req.Status == trial.StatusOpen {
		v := toTrialRequestJSON(req)
		rd.openRequest = &v
	}
	if rd.planSkip, err = s.whatsAppPlanSkip(wsID); err != nil {
		return rd, err
	}
	_, token, wabaID, connected := ps.MarketingCreds(wsID, bot.VerticalPetShop)
	rd.connected = connected
	var client petTemplateClient
	if c := s.waClient(); c != nil {
		client = c
	}
	rows, synced, err := s.petPackState(ctx, ps, client, wsID, token, wabaID, connected && wabaID != "")
	if err != nil {
		return rd, err
	}
	rd.synced = synced
	_, rd.features = petPackView(rows)
	if rd.receiptKey, err = approvedReceiptKey(ps, wsID, petshop.VariantEnglish); err != nil {
		return rd, err
	}
	rd.day, err = ps.CounterDaySummary(ctx, wsID, since)
	return rd, err
}

// view is the admin JSON, with the receipt blockers in the order the owner
// should fix them.
func (rd adminPetReadiness) view(wsID string, since time.Time) adminPetJSON {
	state := string(rd.ent.State)
	period, endsAt := trialPeriod(rd.ent)
	day := rd.day
	out := adminPetJSON{
		WorkspaceID:       wsID,
		Vertical:          rd.pilot.Vertical,
		PetTools:          state,
		Period:            period,
		EndsAt:            endsAt,
		OpenRequest:       rd.openRequest,
		Granted:           petGranted(state),
		Live:              petStateLive(state),
		WhatsAppPlanLive:  rd.planSkip != petshop.ReceiptSkipWANotLive,
		WhatsAppConnected: rd.connected,
		ReceiptTemplate:   rd.features[petshop.PurposeReceipt],
		TemplateSynced:    rd.synced,
		ShopNameSet:       petshop.ReceiptShopName(rd.pilot.Name) != "",
		Blockers:          []string{},
		Last7Days: adminPetWeekJSON{
			Since: since.Format("2006-01-02"), Bills: day.Bills, TotalPaise: day.TotalPaise,
			Total: petshop.FormatRupees(day.TotalPaise), ReceiptsSent: day.ReceiptsSent,
			ReceiptsOnTheWay: day.ReceiptsOnWay, ReceiptsFailed: day.ReceiptsFailed,
			ReceiptsFailedByReason: day.NotOut, ReceiptsNotNeeded: day.ReceiptsNotNeeded,
			adminPetCountsJSON: toAdminPetCounts(rd.pilot.Recent),
		},
		Totals: toAdminPetCounts(rd.pilot.Total),
	}
	for _, b := range []struct {
		blocked bool
		reason  string
	}{
		{rd.pilot.Vertical != bot.VerticalPetShop, scheduler.ReasonVerticalOff},
		{!out.Live, petshop.ReceiptSkipNotLive},
		{rd.planSkip != "", rd.planSkip},
		{!rd.connected, petshop.ReceiptSkipNotConnected},
		{!out.ShopNameSet, petshop.ReceiptSkipShopName},
		{rd.receiptKey == "", petshop.ReceiptSkipNoTemplate},
	} {
		if b.blocked {
			out.Blockers = append(out.Blockers, b.reason)
		}
	}
	out.ReceiptsReady = len(out.Blockers) == 0
	return out
}
