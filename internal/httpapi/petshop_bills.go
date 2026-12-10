package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/ids"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/scheduler"
)

// Counter bills (PET_API.md "Bills"). The server prices every line from the
// catalogue; the client never sends a total.

type billLineJSON struct {
	ProductID      int64  `json:"product_id"`
	Name           string `json:"name"`
	Qty            int    `json:"qty"`
	UnitPricePaise int64  `json:"unit_price_paise"`
	UnitPrice      string `json:"unit_price"`
	LineTotalPaise int64  `json:"line_total_paise"`
	LineTotal      string `json:"line_total"`
	PetID          string `json:"pet_id,omitempty"`
}

type billJSON struct {
	ID            string         `json:"id"`
	Number        string         `json:"number"`
	CustomerID    string         `json:"customer_id"`
	CustomerName  string         `json:"customer_name"`
	CustomerPhone string         `json:"customer_phone"`
	Items         []billLineJSON `json:"items"`
	TotalPaise    int64          `json:"total_paise"`
	Total         string         `json:"total"`
	Payment       string         `json:"payment"` // how the bill was made: cash | upi | due
	PaymentStatus string         `json:"payment_status"`
	// DuePaise is what is still owed: the total for a standing unpaid due bill, else 0.
	DuePaise int64  `json:"due_paise"`
	Due      string `json:"due,omitempty"`
	// PaidAt / PaidVia: when and how the money came in (null while unpaid). A
	// cash/UPI bill was paid when it was made; PaidLater = a due bill settled afterwards.
	PaidAt    *string         `json:"paid_at"`
	PaidVia   *string         `json:"paid_via"`
	PaidLater bool            `json:"paid_later"`
	Status    string          `json:"status"` // delivered | cancelled (voided)
	CreatedAt string          `json:"created_at"`
	UndoUntil string          `json:"undo_until"`
	Receipt   billReceiptJSON `json:"receipt"`
	// Set on create only.
	Replayed         bool   `json:"replayed,omitempty"`
	RemindersConsent string `json:"reminders_consent,omitempty"` // granted | locked_by_customer
}

// toBillJSON: receipt.reason here is the reason key Today's receipts_not_out
// counts by (bot.CounterDaySummary) — change both together.
func toBillJSON(b bot.CounterBill) billJSON {
	o := b.Order
	out := billJSON{ID: o.ID, Number: marketing.OrderNumber(o.ID), CustomerID: b.ProfileID,
		CustomerName: o.CustomerName, CustomerPhone: o.CustomerPhone, Items: make([]billLineJSON, 0, len(o.Items)),
		TotalPaise: o.Amount, Total: petshop.FormatRupees(o.Amount), Payment: o.PaymentProvider,
		PaymentStatus: o.PaymentStatus, Status: o.Status, CreatedAt: o.CreatedAt,
		Receipt: billReceiptJSON{Status: petshop.ReceiptNotQueued, Reason: b.ReceiptSkip}}
	if at, err := time.Parse(time.RFC3339, o.CreatedAt); err == nil {
		out.UndoUntil = at.Add(petshop.UndoWindow).Format(time.RFC3339)
	}
	setBillPayment(&out, b)
	for _, it := range o.Items {
		total := it.AmountEach * int64(it.Qty)
		out.Items = append(out.Items, billLineJSON{ProductID: it.ProductID, Name: it.Name, Qty: it.Qty,
			UnitPricePaise: it.AmountEach, UnitPrice: petshop.FormatRupees(it.AmountEach),
			LineTotalPaise: total, LineTotal: petshop.FormatRupees(total), PetID: it.SubjectID})
	}
	if m := b.Receipt; m != nil {
		out.Receipt = billReceiptJSON{Status: petshop.ReceiptState(m.Status), TemplateKey: m.TemplateKey, SentAt: m.SentAt}
		if m.Status != scheduler.StatusSent {
			out.Receipt.Reason = m.LastError
		}
		if out.Receipt.Status == petshop.ReceiptQueued || out.Receipt.Status == petshop.ReceiptDelayed {
			due := m.DueAt
			out.Receipt.DueAt = &due
		}
	}
	return out
}

// POST /api/pet/bills
func (s *Server) petCreateBill(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	ctx, wsID := r.Context(), workspaceFromCtx(r.Context())
	var req petshop.BillRequest
	if !decodePet(w, r, &req) {
		return
	}
	phone, err := req.Normalize()
	if err != nil {
		petInvalid(w, err)
		return
	}
	if prev, err := ps.CounterBillByKey(ctx, wsID, req.IdempotencyKey); err == nil {
		writeBill(w, http.StatusOK, prev, true)
		return
	}
	in, lines, err := s.buildBill(ps, wsID, phone, req)
	if errors.Is(err, petshop.ErrInvalid) {
		petInvalid(w, err)
		return
	}
	if err != nil {
		s.petInternal(w, err)
		return
	}
	in.ReceiptSkip, err = s.planReceipt(ctx, ps, wsID, phone, req.Language, &in, lines)
	if err != nil {
		s.petInternal(w, err)
		return
	}
	bill, replayed, err := ps.CreateCounterBill(ctx, wsID, in)
	switch {
	case errors.Is(err, petshop.ErrPetNotFound):
		petErr(w, http.StatusBadRequest, petCodePetNotFound, "a pet on this bill is not an active pet of this customer")
	case err != nil:
		s.petInternal(w, err)
	case replayed:
		writeBill(w, http.StatusOK, bill, true)
	default:
		out := toBillJSON(bill)
		if req.RemindersConsent {
			out.RemindersConsent = s.recordCounterConsent(r, ps, wsID, bill.ProfileID)
		}
		writeJSON(w, http.StatusCreated, out)
	}
}

// setBillPayment fills the due / paid fields from the bill's payment columns.
func setBillPayment(out *billJSON, b bot.CounterBill) {
	o := b.Order
	switch {
	case o.Status == petshop.OrderVoidStatus:
	case o.PaymentStatus == "unpaid":
		out.DuePaise, out.Due = o.Amount, petshop.FormatRupees(o.Amount)
	case o.PaymentStatus == "paid" && b.PaidAt != nil:
		at, via := b.PaidAt.UTC().Format(time.RFC3339), b.PaidVia
		out.PaidAt, out.PaidVia, out.PaidLater = &at, &via, true
	case o.PaymentStatus == "paid":
		at, via := o.CreatedAt, o.PaymentProvider
		out.PaidAt, out.PaidVia = &at, &via
	}
}

func writeBill(w http.ResponseWriter, status int, b bot.CounterBill, replayed bool) {
	out := toBillJSON(b)
	out.Replayed = replayed
	writeJSON(w, status, out)
}

// buildBill prices the request server-side into the store input. Nothing is
// written here: new quick items are added to Products by the store, in the
// bill's own transaction.
func (s *Server) buildBill(ps petStore, wsID, phone string, req petshop.BillRequest) (bot.CounterBillInput, []petshop.Line, error) {
	lines, total, err := priceBill(ps, wsID, req.Items)
	if err != nil {
		return bot.CounterBillInput{}, nil, err
	}
	items := make([]bot.OrderItem, len(lines))
	for i, l := range lines {
		items[i] = bot.OrderItem{ProductID: l.ProductID, Name: l.Name, Kind: bot.NormalizeKind(l.Kind), Qty: l.Qty,
			Price: petshop.FormatRupees(l.UnitPricePaise), AmountEach: l.UnitPricePaise, SubjectID: l.PetID}
	}
	return bot.CounterBillInput{OrderID: petshop.NewID(), IdempotencyKey: req.IdempotencyKey, Phone: phone,
		Name: stripUnsafeField(req.Name), Items: items, AmountPaise: total, Payment: req.Payment}, lines, nil
}

// priceBill matches quick items to existing products by name (case-insensitive,
// after stripping unsafe characters), caps how many new ones a bill may add, and
// prices every line server-side.
func priceBill(ps petStore, wsID string, items []petshop.BillItem) ([]petshop.Line, int64, error) {
	list, err := ps.ListProductsByWorkspace(wsID, bot.VerticalPetShop)
	if err != nil {
		return nil, 0, err
	}
	cat := make(map[int64]petshop.CatalogueItem, len(list))
	byName := make(map[string]int64, len(list))
	for _, p := range list {
		paise, priced := bot.ParsePricePaise(p.Price)
		cat[p.ID] = petshop.CatalogueItem{ID: p.ID, Name: p.Name, Kind: p.Kind, PricePaise: paise, Priced: priced, Active: p.Active}
		byName[strings.ToLower(strings.TrimSpace(p.Name))] = p.ID
	}
	added := map[string]bool{}
	for i := range items {
		it := &items[i]
		if !it.IsQuick() {
			continue
		}
		if it.Name = stripUnsafeField(it.Name); it.Name == "" {
			return nil, 0, fmt.Errorf("%w: item %d: a quick item needs a name", petshop.ErrInvalid, i+1)
		}
		key := strings.ToLower(it.Name)
		if id, ok := byName[key]; ok {
			it.MatchProduct(id)
			continue
		}
		if added[key] = true; len(added) > petshop.MaxNewItems {
			return nil, 0, fmt.Errorf("%w: a bill can add at most %d new items — add the rest in Products", petshop.ErrInvalid, petshop.MaxNewItems)
		}
	}
	return petshop.PriceLines(items, cat)
}

// recordCounterConsent records the staff-heard verbal yes to reminders. A
// customer's own earlier "Stop reminders" wins (locked_by_customer). Best-effort:
// the bill is already saved, so a failure is logged and reported as "".
func (s *Server) recordCounterConsent(r *http.Request, ps petStore, wsID, profileID string) string {
	_, _, err := ps.SetConsent(r.Context(), consent.Consent{WorkspaceID: wsID, CustomerProfileID: profileID,
		Category: consent.CategoryReminders, Status: consent.StatusGranted, Source: consent.SourceCounterVerbal,
		CapturedBy: ownerFromCtx(r.Context())})
	switch {
	case errors.Is(err, consent.ErrLocked):
		return "locked_by_customer"
	case err != nil:
		s.log.Warn("counter reminders consent not recorded", "workspace", wsID, "error", err)
		return ""
	}
	return string(consent.StatusGranted)
}

// GET /api/pet/bills/{bid}
func (s *Server) petGetBill(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	b, err := ps.GetCounterBill(r.Context(), workspaceFromCtx(r.Context()), chi.URLParam(r, "bid"))
	if errors.Is(err, petshop.ErrBillNotFound) {
		petNotFound(w)
		return
	}
	if err != nil {
		s.petInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toBillJSON(b))
}

// DELETE /api/pet/bills/{bid} — the counter's Undo: voids the bill and cancels
// its receipt, only within petshop.UndoWindow and before the receipt is sending.
func (s *Server) petVoidBill(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	b, err := ps.VoidCounterBill(r.Context(), workspaceFromCtx(r.Context()), chi.URLParam(r, "bid"), petshop.UndoWindow)
	switch {
	case errors.Is(err, petshop.ErrBillNotFound):
		petNotFound(w)
	case errors.Is(err, petshop.ErrUndoExpired):
		petErr(w, http.StatusConflict, petCodeUndoExpired, err.Error())
	case err != nil:
		s.petInternal(w, err)
	default:
		writeJSON(w, http.StatusOK, toBillJSON(b))
	}
}

// POST /api/pet/bills/{bid}/payment {"method":"cash"|"upi","paid_at":RFC3339?} —
// record that a due bill was paid later. Idempotent: an already-settled bill
// answers 200 with "replayed": true, unchanged. Never sends anything.
func (s *Server) petSettleBill(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	var req petshop.SettleRequest
	if !decodePet(w, r, &req) {
		return
	}
	at, err := req.Normalize(time.Now())
	if err != nil {
		petInvalid(w, err)
		return
	}
	if req.PaidAt == nil {
		at = time.Time{} // paid now: the store stamps the DB clock, the one the bill's time came from
	}
	b, replayed, err := ps.SettleCounterBill(r.Context(), workspaceFromCtx(r.Context()), chi.URLParam(r, "bid"), req.Method, at)
	switch {
	case errors.Is(err, petshop.ErrBillNotFound):
		petNotFound(w)
	case errors.Is(err, petshop.ErrBillCancelled):
		petErr(w, http.StatusConflict, petCodeBillCancelled, err.Error())
	case errors.Is(err, petshop.ErrBillNotDue):
		petErr(w, http.StatusConflict, petCodeBillNotDue, "this bill was already paid at the counter")
	case errors.Is(err, petshop.ErrInvalid):
		petInvalid(w, err)
	case err != nil:
		s.petInternal(w, err)
	default:
		writeBill(w, http.StatusOK, b, replayed)
	}
}

const (
	petBillsMaxDays      = 366 // the furthest back ?since= may reach
	petBillsDefaultDays  = 30
	petBillsDefaultLimit = 50
	petTodayRecent       = 20
)

// GET /api/pet/bills?since=RFC3339&limit=N&customer_id=uuid — counter bills,
// newest first (default: the last 30 days, at most a year back; 50 bills),
// optionally one customer's. Another workspace's customer_id or a non-uuid
// matches nothing: an empty list.
func (s *Server) petListBills(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	since := time.Now().AddDate(0, 0, -petBillsDefaultDays)
	if v := r.URL.Query().Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			petErr(w, http.StatusBadRequest, petCodeInvalid, "since must be an RFC 3339 time")
			return
		}
		since = t
	}
	if floor := time.Now().AddDate(0, 0, -petBillsMaxDays); since.Before(floor) {
		since = floor
	}
	customer := r.URL.Query().Get("customer_id")
	if customer != "" && !ids.ValidUUID(customer) {
		writeJSON(w, http.StatusOK, map[string]any{"bills": []billJSON{}})
		return
	}
	limit := petBillsDefaultLimit
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
		limit = v // the store clamps it
	}
	bills, err := ps.ListCounterBills(r.Context(), workspaceFromCtx(r.Context()), bot.CounterBillFilter{
		Since: since, Limit: limit, CustomerID: customer})
	if err != nil {
		s.petInternal(w, err)
		return
	}
	out := make([]billJSON, 0, len(bills))
	for _, b := range bills {
		out = append(out, toBillJSON(b))
	}
	writeJSON(w, http.StatusOK, map[string]any{"bills": out})
}

// GET /api/pet/today — the Today screen's counter summary for the current IST day.
func (s *Server) petToday(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	ctx, wsID := r.Context(), workspaceFromCtx(r.Context())
	start := petshop.DayStart(time.Now())
	day, err := ps.CounterDaySummary(ctx, wsID, start)
	if err != nil {
		s.petInternal(w, err)
		return
	}
	bills, err := ps.ListCounterBills(ctx, wsID, bot.CounterBillFilter{Since: start, Limit: petTodayRecent})
	if err != nil {
		s.petInternal(w, err)
		return
	}
	recent := make([]billJSON, 0, len(bills))
	for _, b := range bills {
		recent = append(recent, toBillJSON(b))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"date": start.Format("2006-01-02"), "bills_count": day.Bills, "total_paise": day.TotalPaise,
		"total": petshop.FormatRupees(day.TotalPaise), "receipts_failed": day.ReceiptsFailed,
		"receipts_sent": day.ReceiptsSent, "receipts_on_the_way": day.ReceiptsOnWay, "receipts_not_out": day.NotOut,
		"receipts_not_needed": day.ReceiptsNotNeeded, "recent_bills": recent,
	})
}
