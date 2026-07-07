package website

// Page presets (WEBSITE_V4_S9_MULTIPAGE_SPEC §3): the backend is the ONE source for the
// "Add page" starter content — About, Contact, and the 4 policy pages — mirroring how the
// section registry is the one source for "Add section". The editor seeds a fresh page
// from these; the honest India-SMB defaults are fully editable. Legacy sections carry
// their copy in FLAT fields (the live renderer reads section.heading/body/cta); new-type
// sections (image-with-text/team/hours-location/whatsapp-banner/rich-text) carry theirs
// in the Settings map, seeded from the section registry preset (sectionFromPreset) so a
// page preset and an "Add section" produce byte-identical sections.

// PagePreset is a named "Add page" starter: a ready Page (handle/title/kind/nav) plus its
// section list. The editor clones it, may tweak the handle, and drops it into Config.Pages.
type PagePreset struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"` // label in the "Add page" chooser
	Handle   string    `json:"handle"`
	Title    string    `json:"title"`
	Kind     string    `json:"kind"` // page | policy
	Nav      PageNav   `json:"nav"`
	Sections []Section `json:"sections"`
}

// PagePresets returns freshly-built page presets (no shared mutable state with the section
// registry — sectionFromPreset clones every settings map). Order = the "Add page" chooser
// order: About, Contact, then the 4 policies.
func PagePresets() []PagePreset {
	return []PagePreset{
		aboutPreset(),
		contactPreset(),
		policyPreset("refund-policy", "Returns & Refunds", refundPolicyBody),
		policyPreset("shipping-policy", "Shipping & Delivery", shippingPolicyBody),
		policyPreset("privacy-policy", "Privacy Policy", privacyPolicyBody),
		policyPreset("terms-of-service", "Terms of Service", termsBody),
	}
}

// aboutPreset — /about (kind page): hero(compact) → image-with-text(story) → team → cta.
// Composed of legacy sections (flat copy) + S6 sections (from preset). No empty gallery in
// the default (it would ship as a heading over a blank grid); the owner can add one. The
// closing CTA scrolls to the HOME shop section (/#shop off-home), so its copy is
// shop-oriented — not "Chat on WhatsApp" (which the cta section can't link to).
func aboutPreset() PagePreset {
	hero := Section{
		Type: "hero", Visible: true,
		Heading:    "Our story",
		Subheading: "Get to know the people behind our work — and why we do what we do.",
		Settings:   map[string]any{"layout": "compact"},
	}
	story, _ := sectionFromPreset(typeImageWithText)
	team, _ := sectionFromPreset(typeTeam)
	cta := Section{Type: "cta", Visible: true, Heading: "See something you'll love?", CTA: "Browse our products"}
	return PagePreset{
		ID: "about", Name: "About us", Handle: "about", Title: "About us", Kind: PageKindPage,
		Nav:      PageNav{InHeader: true, Order: 1},
		Sections: []Section{hero, story, team, cta},
	}
}

// contactPreset — /contact (kind page): hours-location → contact → whatsapp-banner. The
// v1 "form" is click-to-contact (WhatsApp/call/email links) — no dead submitting form.
func contactPreset() PagePreset {
	hours, _ := sectionFromPreset(typeHoursLocation)
	contact := Section{
		Type: "contact", Visible: true,
		Heading:    "Get in touch",
		Subheading: "Call, email or message us on WhatsApp — we usually reply within minutes.",
	}
	banner, _ := sectionFromPreset(typeWhatsAppBanner)
	return PagePreset{
		ID: "contact", Name: "Contact", Handle: "contact", Title: "Contact", Kind: PageKindPage,
		Nav:      PageNav{InHeader: true, Order: 2},
		Sections: []Section{hours, contact, banner},
	}
}

// policyPreset builds a single-rich-text policy page (kind policy → served under
// /policies/<handle>), footer-linked. The body is an honest, editable default.
func policyPreset(handle, title, body string) PagePreset {
	sec := Section{
		Type: typeRichText, Visible: true,
		Settings: map[string]any{"heading": title, "body": body, "width": "narrow", "align": "left"},
	}
	return PagePreset{
		ID: handle, Name: title, Handle: handle, Title: title, Kind: PageKindPolicy,
		Nav:      PageNav{InFooter: true},
		Sections: []Section{sec},
	}
}

// sectionFromPreset builds a live Section from a registry section type's FIRST preset
// (its Settings + starter Blocks), cloning every map so the result shares no state with
// the global registry. Used ONLY for new-type sections (whose copy lives in Settings);
// legacy sections are built with flat fields. ok=false for an unknown type / no preset —
// callers ignore ok and fall back to a bare (still-valid) section.
func sectionFromPreset(sectionType string) (Section, bool) {
	def, ok := SectionDefByType(sectionType)
	if !ok || len(def.Presets) == 0 {
		return Section{Type: sectionType, Visible: true}, false
	}
	p := def.Presets[0]
	s := Section{Type: sectionType, Visible: true, Settings: cloneSettings(p.Settings)}
	for _, pb := range p.Blocks {
		s.Blocks = append(s.Blocks, Block{Type: pb.Type, Settings: cloneSettings(pb.Settings)})
	}
	return s, true
}

// cloneSettings shallow-copies a settings map (values are scalars/strings) so a seeded
// section never aliases the shared registry preset. nil/empty → nil (stays omitted).
func cloneSettings(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// Honest, editable policy defaults for Indian SMBs (returns window/condition/who-pays;
// dispatch time/couriers/COD/tracking-on-WhatsApp). Kept as plain text (rendered
// whitespace-pre-line) — blank lines separate paragraphs.
const (
	refundPolicyBody = `We want you to love what you buy. If something isn't right, here's how returns work.

Return window: You can request a return within 7 days of delivery.

Condition: Items must be unused and in their original packaging with tags intact. For hygiene reasons, some items (personal care, food) can't be returned unless they arrive damaged.

How to start: Message us on WhatsApp with your order number and a photo, and we'll guide you through it.

Refunds: Once we receive and check the item, we'll refund to your original payment method within 5–7 working days. Return shipping is free if the item was damaged or wrong; otherwise it may be deducted from the refund.

Questions? Just message us — we're happy to help.`

	shippingPolicyBody = `Here's what to expect after you place an order.

Dispatch time: Orders are usually dispatched within 1–2 working days.

Delivery estimate: Most orders arrive within 3–5 working days, depending on your location.

Couriers: We ship through trusted courier partners across India.

Cash on Delivery: COD is available on most pin codes, selected at checkout.

Tracking: We'll share tracking details on WhatsApp as soon as your order ships.

Delays: Festivals, weather or remote pin codes can add a day or two — thank you for your patience.`

	privacyPolicyBody = `Your privacy matters to us. This is how we handle your information.

What we collect: Your name, phone number, delivery address and order details — only what we need to fulfil your order.

How we use it: To process and deliver your orders, send order updates, and answer your questions.

Sharing: We share your details only with our delivery partners, to ship your order. We never sell your data.

Payments: Payments are handled by our secure payment partner; we don't store your card details.

Contact: To update or delete your details, message us on WhatsApp any time.`

	termsBody = `Thanks for shopping with us. By placing an order, you agree to these simple terms.

Orders: An order is confirmed once payment is received (or a COD order is placed). We may cancel and refund an order if an item is out of stock.

Prices: Prices are in Indian Rupees and include applicable taxes unless stated otherwise.

Products: We try to show colours and details as accurately as we can, but slight variations can occur.

Returns: Please see our Returns & Refunds page.

Contact: For anything at all, message us on WhatsApp — we're a small team and always happy to help.`
)
