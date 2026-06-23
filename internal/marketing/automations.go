package marketing

// Automation domain (M3): fire an approved UTILITY template when an order reaches
// a status. Default OFF — the merchant enables each event in settings and picks a
// template. Reuses the template + send machinery; the variable source is the ORDER.

// Order-event triggers (map from the order fulfilment status).
const (
	EventOrderConfirmed = "order_confirmed"
	EventOrderShipped   = "order_shipped"
	EventOrderDelivered = "order_delivered"
)

// AutomationEvents is the canonical ordered list shown in settings.
var AutomationEvents = []string{EventOrderConfirmed, EventOrderShipped, EventOrderDelivered}

// StatusToEvent maps an order fulfilment status to its automation event, or "" when
// no automation applies to that status.
func StatusToEvent(status string) string {
	switch status {
	case "confirmed":
		return EventOrderConfirmed
	case "shipped":
		return EventOrderShipped
	case "delivered":
		return EventOrderDelivered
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

// Automation is one order-event → template rule for a workspace.
type Automation struct {
	WorkspaceID string            `json:"workspace_id"`
	Event       string            `json:"event"`
	Enabled     bool              `json:"enabled"`
	TemplateID  string            `json:"template_id"`
	Variables   []VariableBinding `json:"variables"`
	CreatedAt   string            `json:"created_at,omitempty"`
	UpdatedAt   string            `json:"updated_at,omitempty"`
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
