package marketing

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Order-updates automation drafts (WhatsApp pillar). Owners pick a curated,
// hand-written draft per lifecycle stage, optionally edit it, and submit it to Meta
// for approval. The copy is authored by a human; the named-token → Meta-{{n}}
// conversion is deterministic. There is ZERO LLM anywhere in this feature.

// defaultDraftStoreName stands in for {store_name} when the workspace has no name yet,
// so a submitted template always carries a non-empty sample (Meta requires one) and the
// out-of-window send never interpolates an empty value.
const defaultDraftStoreName = "our store"

// draftTokenSample is the placeholder shown to Meta on submit for each bindable token
// (store_name is filled from the real store name at convert time, not from here).
var draftTokenSample = map[string]string{
	TokenCustomerName: "Aarav",
	TokenOrderNumber:  "1042",
	TokenAmount:       "₹1,299",
}

// draftTokenKind is the SINGLE source of truth for the tokens a curated order draft may
// use and the send-time binding kind each resolves to. store_name binds to a literal
// (the store name baked in when the template is created); the rest bind to the live
// order (see ResolveOrderVariables). tracking_link/review_link are intentionally absent
// — they are not order-bindable and are deferred.
var draftTokenKind = map[string]string{
	TokenCustomerName: BindCustomerName,
	TokenOrderNumber:  BindOrderNumber,
	TokenAmount:       BindAmount,
	TokenStoreName:    BindLiteral,
}

// namedTokenRe matches a single-brace named token like {customer_name}. Meta variables
// ({{1}}) are double-braced with digits, so they never match.
var namedTokenRe = regexp.MustCompile(`\{([a-z_]+)\}`)

// errUnknownDraftToken is returned when a body carries a brace that isn't one of the four
// order-bindable tokens — an unknown ({tracking_link}), malformed ({Customer_Name},
// {order number}), or unclosed ({amount) token that would otherwise reach the customer as
// literal text.
var errUnknownDraftToken = errors.New("unknown token — use only {customer_name}, {order_number}, {amount} or {store_name}")

// LifecycleDraft is one curated, ready-to-edit message for a lifecycle stage. Name is a
// Meta-legal template-name stub (also the draft id the frontend echoes back as
// draft_id); Label is the human title; Body is the {token} copy; Description is the
// one-line "when to use this" shown in the picker.
type LifecycleDraft struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Body        string `json:"body"`
	Description string `json:"description"`
}

// lifecycleDrafts is the curated library, keyed by lifecycle event. Every Body uses only
// the order-bindable tokens ({customer_name} {order_number} {amount} {store_name}) and
// is authored to pass ValidateTemplate after conversion (never starts/ends with a token,
// no two adjacent tokens).
var lifecycleDrafts = map[string][]LifecycleDraft{
	EventOrderConfirmed: {
		{
			Name:        "order_confirmed_thanks",
			Label:       "Thank you + confirmed",
			Body:        "Hi {customer_name}, thanks for your order! Your order {order_number} is confirmed and we're getting it ready. 🎉",
			Description: "A warm thank-you that confirms the order number.",
		},
		{
			Name:        "order_confirmed_amount",
			Label:       "Confirmed with amount",
			Body:        "Hi {customer_name}, your order {order_number} for {amount} is confirmed ✅ We'll let you know as soon as it ships.",
			Description: "Confirms the order along with the amount paid.",
		},
		{
			Name:        "order_confirmed_store",
			Label:       "Confirmed from your store",
			Body:        "Hi {customer_name}, thanks for shopping with {store_name}! Your order {order_number} is confirmed and being packed. 📦",
			Description: "Confirmation branded with your store name.",
		},
	},
	EventOrderShipped: {
		{
			Name:        "order_shipped_on_its_way",
			Label:       "On its way",
			Body:        "Good news, {customer_name}! Your order {order_number} has shipped and is on its way to you. 🚚",
			Description: "Lets the customer know the order has shipped.",
		},
		{
			Name:        "order_shipped_store",
			Label:       "Shipped from your store",
			Body:        "Hi {customer_name}, your order {order_number} from {store_name} is on its way! We'll message you again when it's out for delivery. 🚚",
			Description: "Shipped update branded with your store name.",
		},
		{
			Name:        "order_shipped_thanks",
			Label:       "Shipped + thanks",
			Body:        "Thanks for your patience, {customer_name}! Order {order_number} is packed and has left our store — you'll have it soon. 📦",
			Description: "A friendly shipped note thanking the customer.",
		},
	},
	EventOrderOutForDelivery: {
		{
			Name:        "order_out_for_delivery_today",
			Label:       "Out for delivery today",
			Body:        "Hi {customer_name}, your order {order_number} is out for delivery today 🛵 Please keep your phone handy for the delivery partner.",
			Description: "Heads-up that the order arrives today.",
		},
		{
			Name:        "order_out_for_delivery_store",
			Label:       "Arriving today from your store",
			Body:        "Almost there, {customer_name}! Your order {order_number} from {store_name} is out for delivery and should reach you today. 🎉",
			Description: "Out-for-delivery update branded with your store name.",
		},
	},
	EventOrderDelivered: {
		{
			Name:        "order_delivered_enjoy",
			Label:       "Delivered + enjoy",
			Body:        "Hi {customer_name}, your order {order_number} has been delivered 🎉 We hope you love it — reply here if you need anything at all.",
			Description: "Confirms delivery and offers help.",
		},
		{
			Name:        "order_delivered_thanks",
			Label:       "Delivered + thank you",
			Body:        "Hi {customer_name}, your order {order_number} from {store_name} has arrived 🎉 Thank you for shopping with us!",
			Description: "Delivery thank-you branded with your store name.",
		},
		{
			Name:        "order_delivered_care",
			Label:       "Delivered with a feedback nudge",
			Body:        "Great news, {customer_name} — order {order_number} has been delivered! If anything isn't right, just reply here and we'll sort it out.",
			Description: "Delivery note that invites feedback.",
		},
	},
	EventOrderCancelled: {
		{
			Name:        "order_cancelled_help",
			Label:       "Cancelled + help",
			Body:        "Hi {customer_name}, your order {order_number} has been cancelled. If this wasn't expected, reply here and we'll help sort it out.",
			Description: "Confirms cancellation and offers help.",
		},
		{
			Name:        "order_cancelled_refund",
			Label:       "Cancelled + refund note",
			Body:        "Hi {customer_name}, your order {order_number} for {amount} has been cancelled. Any payment made will be refunded to your original method.",
			Description: "Cancellation with a refund reassurance and the amount.",
		},
		{
			Name:        "order_cancelled_store",
			Label:       "Cancelled from your store",
			Body:        "Hi {customer_name}, your order {order_number} with {store_name} has been cancelled. Reply here if you'd like help placing it again.",
			Description: "Cancellation branded with your store name.",
		},
	},
}

// LifecycleDrafts returns the curated draft library, keyed by lifecycle event.
func LifecycleDrafts() map[string][]LifecycleDraft { return lifecycleDrafts }

// FindLifecycleDraft returns the curated draft for an event by its Name (the draft id),
// or ok=false when the event/name is unknown.
func FindLifecycleDraft(event, name string) (LifecycleDraft, bool) {
	for _, d := range lifecycleDrafts[event] {
		if d.Name == name {
			return d, true
		}
	}
	return LifecycleDraft{}, false
}

// DraftToTemplate converts a curated library draft into a submittable UTILITY Template
// plus the ordered bindings that fill it from an order at send time.
func DraftToTemplate(draft LifecycleDraft, storeName string) (Template, []VariableBinding, error) {
	return ConvertBody(draft.Name, draft.Body, storeName)
}

// ConvertBody turns an owner-facing {token} body into a submittable UTILITY Template:
// it rewrites each named token to Meta's {{n}} (first-appearance order), builds one
// sample per distinct token and the ordered []VariableBinding, and validates the result
// as an owner template (never a SmartSeller-reserved ss_ name).
// Unknown tokens are rejected. storeName fills the {store_name} literal + sample (a
// blank store name falls back to a safe default so the sample is never empty).
// Deterministic and zero-LLM.
func ConvertBody(name, body, storeName string) (Template, []VariableBinding, error) {
	if strings.TrimSpace(storeName) == "" {
		storeName = defaultDraftStoreName
	}
	body = strings.TrimSpace(body)

	// Reject any brace that isn't a recognized {token}. namedTokenRe only matches a valid
	// shape, so stripping the known tokens leaves behind any unknown, malformed, or unclosed
	// token — a leftover brace means the body would ship a literal {...} to the customer.
	leftover := namedTokenRe.ReplaceAllStringFunc(body, func(m string) string {
		if _, ok := draftTokenKind[m[1:len(m)-1]]; ok {
			return ""
		}
		return m
	})
	if strings.ContainsAny(leftover, "{}") {
		return Template{}, nil, errUnknownDraftToken
	}

	// Assign each DISTINCT (now all-valid) token a 1-based position in first-appearance order.
	pos := map[string]int{}
	var order []string
	for _, m := range namedTokenRe.FindAllStringSubmatch(body, -1) {
		tok := m[1]
		if _, seen := pos[tok]; !seen {
			order = append(order, tok)
			pos[tok] = len(order)
		}
	}

	converted := body
	samples := make([]string, len(order))
	bindings := make([]VariableBinding, len(order))
	for _, tok := range order {
		n := pos[tok]
		converted = strings.ReplaceAll(converted, "{"+tok+"}", fmt.Sprintf("{{%d}}", n))
		if draftTokenKind[tok] == BindLiteral { // store_name
			samples[n-1] = storeName
			bindings[n-1] = VariableBinding{Kind: BindLiteral, Value: storeName}
			continue
		}
		samples[n-1] = draftTokenSample[tok]
		bindings[n-1] = VariableBinding{Kind: draftTokenKind[tok]}
	}

	tpl := CleanTemplate(Template{
		Name:            name,
		Category:        CategoryUtility,
		Language:        "en",
		Body:            converted,
		VariableSamples: samples,
		Source:          "curated",
	})
	if err := ValidateOwnerTemplate(tpl); err != nil {
		return Template{}, nil, err
	}
	return tpl, bindings, nil
}

// DefaultDraftTemplateName builds a Meta-legal template name for a lifecycle draft when
// the owner leaves it blank: <event>_<label>_<suffix>, lowercased to ^[a-z0-9_]+$ and
// capped at 60 characters. suffix (a short random token supplied by the caller) keeps
// repeated submits from colliding on Meta's unique-name rule.
func DefaultDraftTemplateName(event, label, suffix string) string {
	name := NormalizeTemplateName(event + "_" + label)
	suffix = NormalizeTemplateName(suffix)
	if suffix != "" {
		if room := maxDraftTemplateName - len(suffix) - 1; len(name) > room {
			if room < 0 {
				room = 0
			}
			name = name[:room]
		}
		name = strings.Trim(name, "_") + "_" + suffix
	} else if len(name) > maxDraftTemplateName {
		name = name[:maxDraftTemplateName]
	}
	return strings.Trim(name, "_")
}

// maxDraftTemplateName caps a derived draft template name (well under Meta's own
// MaxTemplateName so a name stays short + readable).
const maxDraftTemplateName = 60
