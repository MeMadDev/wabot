package marketing

// Automation domain (M3): fire an approved UTILITY template when an order reaches
// a status. Default OFF — the merchant enables each event in settings and picks a
// template. Reuses the template + send machinery; the variable source is the ORDER.

// Order-event triggers (map from the order fulfilment status). These strings are the
// ONE canonical event vocabulary — they key the automation config row
// (marketing_automations.event), the exactly-once ledger (order_notifications.event),
// and StatusToEvent below. The `order_` prefix is retained from the original M3
// automations so existing saved rows keep matching (no read-migration needed).
// order_out_for_delivery is new in B2; it fires only from the courier webhook (B1),
// never from a manual status update.
const (
	EventOrderConfirmed      = "order_confirmed"
	EventOrderShipped        = "order_shipped"
	EventOrderOutForDelivery = "order_out_for_delivery"
	EventOrderDelivered      = "order_delivered"
	EventOrderCancelled      = "order_cancelled"
)

// AutomationEvents is the canonical ordered list of customer-facing lifecycle stages
// shown in settings (confirmed → shipped → out for delivery → delivered → cancelled).
// returned/RTO is owner-only (no customer message) and is not listed here.
var AutomationEvents = []string{EventOrderConfirmed, EventOrderShipped, EventOrderOutForDelivery, EventOrderDelivered, EventOrderCancelled}

// IsAutomationEvent reports whether event is one of the canonical lifecycle stages.
func IsAutomationEvent(event string) bool {
	for _, ev := range AutomationEvents {
		if ev == event {
			return true
		}
	}
	return false
}

// StatusToEvent maps an order fulfilment status to its lifecycle event, or "" when no
// customer message applies (e.g. pending/packed/returned). "out_for_delivery" arrives
// only via the courier webhook (B1); the five mapped statuses are the customer stages
// that message.
func StatusToEvent(status string) string {
	switch status {
	case "confirmed":
		return EventOrderConfirmed
	case "shipped":
		return EventOrderShipped
	case "out_for_delivery":
		return EventOrderOutForDelivery
	case "delivered":
		return EventOrderDelivered
	case "cancelled":
		return EventOrderCancelled
	}
	return ""
}

// Order-context variable binding kinds (in addition to BindLiteral). Automations
// fill template variables from the order, not from a contact.
const (
	BindCustomerName = "customer_name"
	BindOrderNumber  = "order_number"
	BindAmount       = "amount"
	BindStatus       = "status"
)

// OrderContext is the order data an automation can interpolate into a template.
// (The httpapi layer maps a bot.Order into this so marketing imports no bot type.)
type OrderContext struct {
	CustomerName string
	OrderNumber  string
	Amount       string // formatted, e.g. "₹1,799"
	Status       string
}

// ResolveOrderVariables fills a template's body params ({{1}}..{{n}}) from an
// automation's bindings against the order.
func ResolveOrderVariables(bindings []VariableBinding, o OrderContext) []string {
	out := make([]string, len(bindings))
	for i, b := range bindings {
		switch b.Kind {
		case BindCustomerName:
			out[i] = o.CustomerName
		case BindOrderNumber:
			out[i] = o.OrderNumber
		case BindAmount:
			out[i] = o.Amount
		case BindStatus:
			out[i] = o.Status
		default: // BindLiteral
			out[i] = b.Value
		}
	}
	return out
}

// Automation is one order-event lifecycle-message rule for a workspace. It carries
// two independent bodies: FreeformBody is the owner's editable plain-text copy sent
// inside the 24h service window ({token} substitution, no fee); TemplateID +
// Variables is the approved UTILITY template sent out of window ({{n}} substitution,
// paid). An empty FreeformBody falls back to the seeded default copy (see
// DefaultAutomationBody).
type Automation struct {
	WorkspaceID  string            `json:"workspace_id"`
	Event        string            `json:"event"`
	Enabled      bool              `json:"enabled"`
	FreeformBody string            `json:"freeform_body"`
	TemplateID   string            `json:"template_id"`
	Variables    []VariableBinding `json:"variables"`
	CreatedAt    string            `json:"created_at,omitempty"`
	UpdatedAt    string            `json:"updated_at,omitempty"`
}

// AutomationStore is the automations persistence surface (Postgres).
type AutomationStore interface {
	// ListMarketingAutomations returns the saved automations (may be fewer than the
	// full event list — unsaved events are treated as disabled).
	ListMarketingAutomations(wsID string) ([]Automation, error)
	// GetMarketingAutomation returns the automation for an event, or a zero-value
	// (disabled) Automation when none is saved.
	GetMarketingAutomation(wsID, event string) (Automation, error)
	SaveMarketingAutomation(wsID string, a Automation) error
}
