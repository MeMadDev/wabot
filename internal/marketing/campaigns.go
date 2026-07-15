package marketing

// Campaign domain (M2): send one approved template to an audience of opted-in
// contacts, tracking each recipient through the delivery lifecycle.

// Campaign status lifecycle.
const (
	CampaignDraft   = "draft"
	CampaignSending = "sending"
	CampaignDone    = "done"
	CampaignFailed  = "failed"
)

// Per-recipient send status (mirrors the WhatsApp delivery lifecycle; queued is our
// pre-send state before a wamid exists).
const (
	SendQueued    = "queued"
	SendSent      = "sent"
	SendDelivered = "delivered"
	SendRead      = "read"
	SendFailed    = "failed"
)

// Variable binding kinds — how a template {{n}} is filled per recipient.
const (
	BindLiteral   = "literal"   // a fixed value for everyone (Value)
	BindName      = "name"      // the contact's name
	BindPhone     = "phone"     // the contact's phone
	BindAttribute = "attribute" // a contact attribute keyed by Value
)

// VariableBinding maps one template variable ({{1}}, {{2}}, …, in order) to a
// source. For BindAttribute, Value is the attribute key; for BindLiteral, Value is
// the literal text.
type VariableBinding struct {
	Kind  string `json:"kind"`
	Value string `json:"value,omitempty"`
}

// AudienceFilter selects recipients. MVP: always opted-in contacts, optionally
// narrowed to any of these tags (empty = every opted-in contact).
type AudienceFilter struct {
	Tags []string `json:"tags,omitempty"`
}

// Campaign is one template broadcast.
type Campaign struct {
	ID             string            `json:"id"`
	WorkspaceID    string            `json:"workspace_id"`
	Name           string            `json:"name"`
	TemplateID     string            `json:"template_id"`
	TemplateName   string            `json:"template_name"`
	Language       string            `json:"language"`
	Variables      []VariableBinding `json:"variables"`
	Audience       AudienceFilter    `json:"audience"`
	Status         string            `json:"status"`
	TotalCount     int               `json:"total_count"`
	SentCount      int               `json:"sent_count"`
	DeliveredCount int               `json:"delivered_count"`
	ReadCount      int               `json:"read_count"`
	FailedCount    int               `json:"failed_count"`
	CreatedAt      string            `json:"created_at"`
	UpdatedAt      string            `json:"updated_at"`
}

// CampaignSend is one recipient's record within a campaign.
type CampaignSend struct {
	ID          string `json:"id"`
	CampaignID  string `json:"campaign_id"`
	WorkspaceID string `json:"workspace_id"`
	ContactID   string `json:"contact_id,omitempty"`
	Phone       string `json:"phone"`
	WAMessageID string `json:"wa_message_id,omitempty"`
	Status      string `json:"status"`
	ErrorReason string `json:"error_reason,omitempty"`
	CreatedAt   string `json:"created_at"`
}

// ResolveVariables produces the ordered template body parameters ({{1}}..{{n}}) for
// one contact from the campaign's bindings. A field binding that resolves empty
// stays empty — the caller decides how to handle it (WhatsApp rejects empty params,
// so such a recipient is recorded as failed rather than sent).
func ResolveVariables(bindings []VariableBinding, c Contact) []string {
	out := make([]string, len(bindings))
	for i, b := range bindings {
		switch b.Kind {
		case BindName:
			out[i] = c.Name
		case BindPhone:
			out[i] = c.Phone
		case BindAttribute:
			out[i] = c.Attributes[b.Value]
		default: // BindLiteral
			out[i] = b.Value
		}
	}
	return out
}

// HasEmptyParam reports whether any resolved parameter is blank (WhatsApp rejects
// empty template parameters — used to fail such a recipient before calling Meta).
func HasEmptyParam(params []string) bool {
	for _, p := range params {
		if p == "" {
			return true
		}
	}
	return false
}

// CampaignStore is the campaign persistence surface (Postgres). Split from the main
// marketing.Store so the campaign concern is grouped (TEAM R2); bot.PostgresStore
// implements both.
type CampaignStore interface {
	ListMarketingCampaigns(wsID string) ([]Campaign, error)
	GetMarketingCampaign(wsID, id string) (Campaign, error)
	CreateMarketingCampaign(wsID string, c Campaign) (Campaign, error)
	SetMarketingCampaignStatus(wsID, id, status string) error
	// SetMarketingCampaignSending marks a campaign 'sending' and records the planned
	// audience size (total_count) in one step, at send time.
	SetMarketingCampaignSending(wsID, id string, total int) error

	// ListOptedInContacts returns the audience: opted-in contacts, optionally
	// narrowed to any of the given tags (nil/empty = all opted-in).
	ListOptedInContacts(wsID string, tags []string) ([]Contact, error)

	// CreateCampaignSend inserts a queued send row and returns it (with id).
	CreateCampaignSend(s CampaignSend) (CampaignSend, error)
	// SetCampaignSendResult records the outcome of a send attempt (wamid+status, or
	// failed+reason) and refreshes the parent campaign's counters.
	SetCampaignSendResult(sendID, wamid, status, reason string) error
	// UpdateCampaignSendByWAMID advances a send's delivery status from a webhook
	// (no downgrade) and refreshes counters. ok=false when no send matches.
	UpdateCampaignSendByWAMID(wamid, status, reason string) (ok bool)
	ListCampaignSends(wsID, campaignID string) ([]CampaignSend, error)

	// CountBroadcastsSent returns how many campaign messages have actually been sent
	// for the workspace — a send counts once it reaches 'sent' or beyond (delivered,
	// read), matching Campaign.SentCount roll-up semantics.
	CountBroadcastsSent(wsID string) (int, error)
}
