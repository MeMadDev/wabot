package httpapi

import (
	"context"
	"strings"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/marketing"
)

// Order-lifecycle messaging (WhatsApp pillar B2). ONE unified, window-routed,
// exactly-once, zero-LLM send replaces the old double-fire (notifyCustomer's
// hard-coded free-form + fireOrderAutomation's template). It is called by the
// order-status endpoint and the staff-order confirm today, and is designed for the
// courier webhook (B1) to reuse as-is — pass the resolved event and it does the rest.

// sendOrderLifecycleMessage sends a customer's order-lifecycle update for an event
// (order_confirmed / order_shipped / order_out_for_delivery / order_delivered).
// Best-effort + detached: it never blocks or fails the order flow. Idempotent per
// (order, event); routes to free-form in the 24h window or the approved template out
// of it; honours opt-out; substitutes deterministic {tokens} with no LLM. Every send
// goes out from the number of the ORDER's mode (order.Vertical), never the other
// mode's.
func (s *Server) sendOrderLifecycleMessage(ctx context.Context, wsID string, order bot.Order, event string) {
	s.deliverOrderLifecycle(ctx, wsID, order, event, serverLifecycleTransport{s})
}

// orderLifecycleTransport is the send seam, so the idempotency + window-routing logic
// in deliverOrderLifecycle is unit-testable without a live WhatsApp client. *Server
// wires the real free-form (notifyCustomer → SystemReply) and approved-template
// paths. b is the mode's connected bot (nil: none), looked up once per send.
type orderLifecycleTransport interface {
	freeform(ctx context.Context, wsID, vertical string, b *bot.BotConfig, phone, text string)
	template(ctx context.Context, wsID string, order bot.Order, auto marketing.Automation)
}

type serverLifecycleTransport struct{ s *Server }

func (t serverLifecycleTransport) freeform(ctx context.Context, wsID, vertical string, b *bot.BotConfig, phone, text string) {
	t.s.notifyCustomer(ctx, wsID, vertical, b, phone, text)
}

func (t serverLifecycleTransport) template(ctx context.Context, wsID string, order bot.Order, auto marketing.Automation) {
	t.s.sendOrderTemplate(ctx, wsID, order, auto)
}

// deliverOrderLifecycle is the testable core: resolve the owner's automation, claim
// exactly-once, honour opt-out, and route by the 24h window. tx performs the actual
// send. The order's phone may be typed any way ("98765 43210"); opt-outs, the
// window and both sends are keyed by WhatsApp's wa_id, so it is normalized once
// here and only that value is used below.
func (s *Server) deliverOrderLifecycle(ctx context.Context, wsID string, order bot.Order, event string, tx orderLifecycleTransport) {
	phone := marketing.NormalizePhone(order.CustomerPhone)
	if event == "" || phone == "" {
		return
	}
	// Order updates are a Products-mode automation (marketing_automations is not
	// per mode yet): a Pets order or counter bill never sends one.
	if order.Vertical != bot.VerticalNone {
		s.log.Info("order lifecycle skip: not a Products-mode order", "event", event, "order", order.ID, "vertical", order.Vertical)
		return
	}
	order.CustomerPhone = phone

	// The owner's automation (editable copy + optional approved template). A booking
	// stage that means nothing for an appointment (shipped, out for delivery) sends
	// only the owner's own words: with our seeded copy it is skipped here, before the
	// claim, so it leaves no ledger row, no send and no count.
	auto := marketing.Automation{WorkspaceID: wsID, Event: event}
	if as, ok := s.marketingAutomationStore(); ok {
		if a, err := as.GetMarketingAutomation(wsID, event); err == nil {
			auto = a
		}
	}
	body := strings.TrimSpace(auto.FreeformBody)
	ownWords := !marketing.IsDefaultAutomationBody(event, body)
	if orderNoun(order) == "booking" && marketing.SkippedForBooking(event) && !ownWords {
		s.log.Info("order lifecycle skip: stage has no meaning for a booking", "event", event, "order", order.ID)
		return
	}

	// 1. Exactly-once. Claim BEFORE any send so a re-fired courier webhook or a
	// re-saved status can never double-send. No ledger (file mode) → no guard, dev only.
	if led, ok := s.store.(marketing.OrderNotificationLedger); ok {
		claimed, err := led.ClaimOrderNotification(order.ID, event)
		if err != nil {
			s.log.Warn("order lifecycle ledger claim failed", "event", event, "order", order.ID, "error", err)
			return
		}
		if !claimed {
			return // already sent for this (order, event)
		}
	}

	// 2. Opt-out: a STOP to the order's mode (whose number sends it), or the legacy
	// all-mode flag, suppresses every lifecycle message. Fails closed: when the
	// opt-out cannot be read, nothing is sent.
	if oo, ok := s.store.(marketing.OptOutStore); ok {
		out, err := oo.OptedOutOfMode(ctx, wsID, order.Vertical, phone)
		if err != nil {
			s.log.Error("order lifecycle skip: opt-out lookup failed", "event", event, "order", order.ID, "error", err)
			return
		}
		if out {
			s.log.Info("order lifecycle skip: contact opted out", "event", event, "order", order.ID)
			return
		}
	}

	// 3. An unconfigured event defaults ON with the seeded copy, so a workspace that
	// never opened the editor still gets the message; a saved row can switch a stage off.
	if !lifecycleEnabled(auto) {
		return
	}

	// 4. Window route. In window → the owner's free-form copy (no fee). Out of window →
	// the approved UTILITY template (paid); never free-form (Meta disallows it out of
	// window). No approved template out of window → a logged skip, not a fallback.
	// The owner's own words go out exactly as written; our seeded copy follows the
	// customer's language (decisions LOG 2026-12-13).
	if s.orderContactInWindow(wsID, order.Vertical, phone) {
		b := s.connectedBot(wsID, order.Vertical)
		lang := langdetect.English
		if !ownWords {
			lang = s.customerLanguage(b, phone)
			body = marketing.DefaultAutomationBodyIn(event, orderNoun(order), lang)
		}
		text := marketing.RenderLifecycleBody(body, s.lifecycleTokens(ctx, wsID, order, body, lang))
		if strings.TrimSpace(text) == "" {
			return
		}
		tx.freeform(ctx, wsID, order.Vertical, b, phone, text)
		return
	}
	if auto.TemplateID == "" {
		s.log.Info("order lifecycle skip: outside 24h window and no approved template", "event", event, "order", order.ID)
		return
	}
	tx.template(ctx, wsID, order, auto)
}

// lifecycleEnabled reports whether an order-lifecycle event should send. An unsaved
// event (the store's zero-value default leaves updated_at empty) defaults ON — that
// preserves the always-sent status update for owners who never open the editor; a
// saved row is honoured, so an owner can turn a stage off.
func lifecycleEnabled(a marketing.Automation) bool {
	if a.UpdatedAt == "" {
		return true
	}
	return a.Enabled
}

// orderContactInWindow reports whether the customer is inside the 24h free-form window
// of the given mode's number (reuses the campaign Smart Send window check). With no
// window capability (file mode) or no connected number in that mode it assumes
// in-window — a best-effort free-form attempt, whose only downside on a
// genuinely-closed window is a logged send failure (never a wrong fee), matching the
// pre-B2 behaviour.
func (s *Server) orderContactInWindow(wsID, vertical, phone string) bool {
	conn, ok := s.marketingConn()
	ws, ok2 := s.store.(marketing.WindowStore)
	if !ok || !ok2 {
		return true
	}
	phoneNumberID, _, _, connected := conn.MarketingCreds(wsID, vertical)
	if !connected {
		return true
	}
	// Inbound rows are keyed by WhatsApp's wa_id (91XXXXXXXXXX).
	phone = marketing.NormalizePhone(phone)
	if phone == "" {
		return false
	}
	in, err := ws.InWindowPhones(wsID, phoneNumberID, []string{phone})
	if err != nil {
		s.log.Warn("order lifecycle window check failed — assuming in window", "workspace", wsID, "error", err)
		return true
	}
	return in[phone]
}

// lifecycleTokens builds the deterministic {token} → value map for a lifecycle body.
// Every value is pre-formatted by code (money as a ₹ string) — the LLM never sees it.
// review_link + store_name are resolved only when the body references them (they cost
// a query/API call); tracking_link is always present so its line drops cleanly.
// lang picks the stand-in for a missing name ("there" in English); an owner's own
// body is always rendered with English.
func (s *Server) lifecycleTokens(ctx context.Context, wsID string, order bot.Order, body string, lang langdetect.Lang) map[string]string {
	v := map[string]string{
		marketing.TokenCustomerName: firstNameIn(order.CustomerName, lang),
		marketing.TokenOrderNumber:  marketing.OrderNumber(order.ID),
		marketing.TokenAmount:       formatINR(order.Amount),
		// Populated by "approve & ship" (B1): a shipped order carries its courier
		// tracking URL. Empty (unshipped) → the {tracking_link} line drops cleanly.
		marketing.TokenTrackingLink: order.TrackingURL,
	}
	if strings.Contains(body, "{"+marketing.TokenReviewLink+"}") {
		v[marketing.TokenReviewLink] = s.reviewLinkFor(ctx, wsID)
	}
	if strings.Contains(body, "{"+marketing.TokenStoreName+"}") {
		v[marketing.TokenStoreName] = s.storeNameFor(wsID)
	}
	return v
}

// reviewLinkFor returns the review-landing URL when the workspace's Reviews landing
// would actually serve (the same resolveLanding + Enabled gate the public page 404s
// on), else "" so the review-ask line drops — never link a dead-end.
func (s *Server) reviewLinkFor(ctx context.Context, wsID string) string {
	_, landing, ok := s.resolveLanding(ctx, wsID)
	if !ok || !landing.Enabled {
		return ""
	}
	return s.appBase() + "/review/" + wsID
}

// storeNameFor resolves the {store_name} token from the workspace name ("" when
// unavailable).
func (s *Server) storeNameFor(wsID string) string {
	if wss, ok := s.store.(bot.WorkspaceStore); ok {
		if ws, err := wss.GetWorkspace(wsID); err == nil {
			return ws.Name
		}
	}
	return ""
}

// orderNoun is "booking" for a service booking, else "order".
func orderNoun(o bot.Order) string {
	if o.Kind == "booking" {
		return "booking"
	}
	return "order"
}

// sendOrderTemplate sends an automation's approved UTILITY template for an order (the
// out-of-window path). It no-ops with a logged skip when the template is missing,
// unapproved, has a header or link variable (saved before saveAutomation refused
// those: an order fills body variables only), or the number isn't connected. Fills
// {{n}} body params from the order.
func (s *Server) sendOrderTemplate(ctx context.Context, wsID string, order bot.Order, auto marketing.Automation) {
	ms, ok := s.marketingStore()
	conn, ok2 := s.marketingConn()
	client := s.waClient()
	if !ok || !ok2 || client == nil || auto.TemplateID == "" {
		return
	}
	tpl, err := ms.GetMarketingTemplate(wsID, bot.VerticalNone, auto.TemplateID)
	if err != nil || tpl.MetaStatus != marketing.TemplateApproved {
		s.log.Info("order lifecycle skip: template unavailable or unapproved", "event", auto.Event, "order", order.ID)
		return
	}
	if marketing.HasHeaderOrLinkVariable(tpl) {
		s.log.Warn("order lifecycle skip: template has a header or link variable an order cannot fill",
			"event", auto.Event, "order", order.ID, "template", tpl.ID)
		return
	}
	phoneNumberID, token, _, connected := conn.MarketingCreds(wsID, order.Vertical)
	if !connected {
		s.log.Info("order lifecycle skip: not_connected",
			"event", auto.Event, "order", order.ID, "vertical", order.Vertical)
		return
	}
	octx := marketing.OrderContext{
		CustomerName: order.CustomerName,
		OrderNumber:  marketing.OrderNumber(order.ID),
		Amount:       formatINR(order.Amount),
		Status:       order.Status,
	}
	msg := buildBaseTemplateMessage(tpl.MetaName(), tpl.Language, tpl)
	msg.BodyParams = marketing.ResolveOrderVariables(auto.Variables, octx)
	if err := s.checkWhatsAppSend(wsID, 1); err != nil {
		s.log.Warn("order lifecycle skip: whatsapp plan gate", "event", auto.Event, "order", order.ID, "reason", err.Error())
		return
	}
	if _, serr := client.SendTemplate(ctx, token, phoneNumberID, order.CustomerPhone, msg); serr != nil {
		s.log.Warn("order lifecycle template send failed", "event", auto.Event, "order", order.ID, "error", serr)
		return
	}
	s.recordWhatsAppSends(wsID, 1)
	s.log.Info("order lifecycle template sent", "event", auto.Event, "order", order.ID)
}
