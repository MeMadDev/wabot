package marketing

// Campaign domain (M2): send one approved template to an audience of opted-in
// contacts, tracking each recipient through the delivery lifecycle.

// Campaign status lifecycle. 'partial' marks a broadcast that stopped mid-send —
// typically a process restart that orphaned the worker — and can be resumed.
const (
	CampaignDraft   = "draft"
	CampaignSending = "sending"
	CampaignPartial = "partial"
	CampaignDone    = "done"
	CampaignFailed  = "failed"
)

// Per-recipient send status (mirrors the WhatsApp delivery lifecycle; queued is our
// pre-send state before a wamid exists). Failed is a send Meta refused or that
// errored on the way; skipped is a recipient the campaign refused before calling
// Meta (CampaignFill.Resolve: a blank with no value, an unsafe link value). A
// skipped row never has a wamid, so delivery webhooks never reach it, and Resume
// re-resolves it (the contact may have been fixed since).
const (
	SendQueued    = "queued"
	SendSent      = "sent"
	SendDelivered = "delivered"
	SendRead      = "read"
	SendFailed    = "failed"
	SendSkipped   = "skipped"
)

// Transport records HOW a campaign message went out (Smart Send). 'template' is a
// paid approved-template send; 'freeform' is a zero-fee free-form mirror sent to a
// recipient inside the 24-hour window. Every existing row is a template send (the
// column defaults to 'template'), so a normal campaign is unaffected.
const (
	TransportTemplate = "template"
	TransportFreeform = "freeform"
)

// DefaultMarketingRatePaise is the assumed per-message marketing-template fee (in
// paise) used to estimate Smart Send savings. Overridable via MARKETING_MSG_RATE_PAISE
// (see the server construction). A rough India marketing-conversation rate.
const DefaultMarketingRatePaise = 85

// Variable binding kinds — how a template {{n}} is filled per recipient.
const (
	BindLiteral   = "literal"   // a fixed value for everyone (Value)
	BindName      = "name"      // the contact's name
	BindPhone     = "phone"     // the contact's phone
	BindAttribute = "attribute" // a contact attribute keyed by Value
)

// VariableBinding maps one template variable ({{1}}, {{2}}, …, in order) to a
// source. For BindAttribute, Value is the attribute key; for BindLiteral, Value is
// the literal text. Fallback fills a name or attribute binding that is blank for a
// contact. Slot is which part of the template it fills (campaign_params.go). It
// is stored but never on the wire: the CRM sends and reads one list per slot
// (variables, header_variables, url_variables), Packed sets Slot from the list a
// binding came in (overwriting any slot the request carried), and MarshalJSON
// clears it.
type VariableBinding struct {
	Kind     string `json:"kind"`
	Value    string `json:"value,omitempty"`
	Fallback string `json:"fallback,omitempty"`
	Slot     string `json:"slot,omitempty"`
}

// AudienceFilter selects recipients. Always opted-in contacts, then narrowed by ONE
// selection: a dynamic Segment (a spine-derived audience like "lapsed buyers") when
// set, otherwise any of these Tags. Empty on both = every opted-in contact. Segment is
// additive — an old campaign with only Tags is unchanged.
type AudienceFilter struct {
	Tags    []string `json:"tags,omitempty"`
	Segment string   `json:"segment,omitempty"`
}

// Campaign is one template broadcast.
type Campaign struct {
	ID           string            `json:"id"`
	WorkspaceID  string            `json:"workspace_id"`
	Name         string            `json:"name"`
	TemplateID   string            `json:"template_id"`
	TemplateName string            `json:"template_name"`
	Language     string            `json:"language"`
	Variables    []VariableBinding `json:"variables"`
	Audience     AudienceFilter    `json:"audience"`
	Status       string            `json:"status"`
	// Vertical is the campaign's mode ("" = Products, "pet_shop" = Pets): its
	// audience and sending number. Server-side only (the CRM reads its own mode).
	Vertical       string `json:"-"`
	TotalCount     int    `json:"total_count"`
	SentCount      int    `json:"sent_count"`
	DeliveredCount int    `json:"delivered_count"`
	ReadCount      int    `json:"read_count"`
	FailedCount    int    `json:"failed_count"`
	// SkippedCount is the recipients refused before Meta was called, never
	// reached in a later run (omitted when 0). FailedCount does not include them.
	SkippedCount int    `json:"skipped_count,omitempty"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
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
	Transport   string `json:"transport"` // template | freeform (Smart Send)
	CreatedAt   string `json:"created_at"`
}

// DonePhones returns the set of recipient phones already reached in a good terminal
// state (sent/delivered/read) across the given send rows. Campaign resume uses this
// to skip contacts a prior run already delivered to, re-attempting only the rest.
func DonePhones(sends []CampaignSend) map[string]bool {
	done := make(map[string]bool, len(sends))
	for _, s := range sends {
		switch s.Status {
		case SendSent, SendDelivered, SendRead:
			done[s.Phone] = true
		}
	}
	return done
}

// CampaignStore is the campaign persistence surface (Postgres). Split from the main
// marketing.Store so the campaign concern is grouped (TEAM R2); bot.PostgresStore
// implements both.
type CampaignStore interface {
	// Campaigns belong to one mode (vertical); another mode's campaign is
	// "campaign not found".
	ListMarketingCampaigns(wsID, vertical string) ([]Campaign, error)
	GetMarketingCampaign(wsID, vertical, id string) (Campaign, error)
	CreateMarketingCampaign(wsID, vertical string, c Campaign) (Campaign, error)
	SetMarketingCampaignStatus(wsID, id, status string) error
	// TryMarkCampaignSending atomically moves a campaign to 'sending' and records the
	// planned audience size (total_count) ONLY when its current status is one of
	// allowedFrom, in a single conditional UPDATE. Returns ok=true iff exactly one row
	// moved — the caller that wins launches the worker; racing callers get ok=false and
	// must stand down. Gates both the initial send (from draft) and resume (from
	// partial/failed) against a double-send / re-blast.
	TryMarkCampaignSending(wsID, id string, allowedFrom []string, total int) (ok bool, err error)
	// ReconcileStuckCampaigns flips every campaign left 'sending' (a worker orphaned
	// by a process restart mid-broadcast) to 'partial' so it surfaces as resumable.
	// Returns the count moved. Called once at boot, across all workspaces.
	ReconcileStuckCampaigns() (int, error)

	// ListOptedInContacts returns the mode's audience: opted-in contacts whose
	// customer is a member of the mode and has not opted out of it (nor of every
	// mode), narrowed by the campaign's AudienceFilter — its dynamic Segment when
	// set (resolved from the spine), otherwise its Tags. A zero filter = all of them.
	ListOptedInContacts(wsID, vertical string, filter AudienceFilter) ([]Contact, error)

	// CreateCampaignSend inserts a queued send row and returns it (with id).
	CreateCampaignSend(s CampaignSend) (CampaignSend, error)
	// SetCampaignSendResult records the outcome of a send (wamid+status,
	// failed+reason, or skipped+reason) plus the transport it used
	// (template|freeform, Smart Send), deletes the phone's earlier skipped row in
	// the campaign, and refreshes the parent campaign's counters.
	SetCampaignSendResult(sendID, wamid, status, reason, transport string) error
	// DropStaleCampaignSkips deletes the campaign's skipped rows for phones not
	// in keep (a resume's re-resolved audience) and refreshes the counters.
	DropStaleCampaignSkips(wsID, campaignID string, keep []string) error
	// UpdateCampaignSendByWAMID advances a send's delivery status from a webhook
	// (no downgrade) and refreshes counters. ok=false when no send matches. It never
	// touches transport (a delivery update can't change how the message went out).
	UpdateCampaignSendByWAMID(wamid, status, reason string) (ok bool)
	ListCampaignSends(wsID, campaignID string) ([]CampaignSend, error)

	// CampaignFreeformDelivered counts the campaign's free-form (Smart Send) messages
	// that were actually received — transport='freeform' AND status in delivered|read.
	// Multiplied by the message rate to report the money saved.
	CampaignFreeformDelivered(campaignID string) (int, error)

	// CountBroadcastsSent returns how many campaign messages have actually been sent
	// for the workspace's mode (its campaigns) — a send counts once it reaches 'sent' or beyond (delivered,
	// read), matching Campaign.SentCount roll-up semantics.
	CountBroadcastsSent(wsID, vertical string) (int, error)

	// CampaignAttributionCounts returns the campaign's reply attribution: replied =
	// distinct contacts whose inbound messages were stamped with this campaign, and
	// leads = the subset of those flagged as an enquiry with buying intent
	// low|medium|high. Distinct-contact counting is deliberate — these count people,
	// not rows.
	CampaignAttributionCounts(campaignID string) (replied, leads int, err error)
}

// WindowStore is an optional capability (type-asserted from a CampaignStore, like
// CampaignAttributor) that reports which recipients are currently inside the 24-hour
// WhatsApp customer-service window for a workspace's number — those who sent an
// inbound message recently. Smart Send mirrors a template as a free-form message for
// exactly these recipients (no template fee). A store that doesn't implement it (file
// mode) simply disables Smart Send; every recipient then gets the paid template.
type WindowStore interface {
	// InWindowPhones returns the subset of phones with a recent inbound WhatsApp
	// message to (wsID, phoneNumberID) — i.e. still inside the free-form window.
	InWindowPhones(wsID, phoneNumberID string, phones []string) (map[string]bool, error)
}
