package outbound

import (
	"encoding/json"
	"fmt"
	"strings"
)

// This file defines the JSON contract the generator LLM must follow and the
// parser that turns that JSON into typed Messages. Pairing a strict contract
// with Validate() is what makes the generate -> validate -> correct loop work.

// wireBatch is the top-level JSON object the model returns.
type wireBatch struct {
	Messages []wireMessage `json:"messages"`
}

type wireMessage struct {
	Type         string        `json:"type"`
	Name         string        `json:"name,omitempty"`     // TypeTemplate
	Note         string        `json:"note,omitempty"`     // TypeNotify
	Kind         string        `json:"kind,omitempty"`     // TypeNotify: order|enquiry|complaint|unanswered
	Question     string        `json:"question,omitempty"` // TypeNotify kind unanswered
	Intent       string        `json:"intent,omitempty"`   // TypeNotify: none|low|medium|high
	Body         string        `json:"body,omitempty"`
	ImageLink    string        `json:"image_link,omitempty"`
	ImageCaption string        `json:"image_caption,omitempty"`
	BodyText     string        `json:"body_text,omitempty"`
	Buttons      []wireButton  `json:"buttons,omitempty"`
	ListCTA      string        `json:"list_cta,omitempty"`
	Sections     []wireSection `json:"sections,omitempty"`
	Category     string        `json:"category,omitempty"` // TypeCatalogue: optional category filter
}

type wireButton struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type wireRow struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

type wireSection struct {
	Title string    `json:"title,omitempty"`
	Rows  []wireRow `json:"rows"`
}

// ParseMessages decodes the model's JSON batch into typed Messages. It tolerates
// markdown code fences the model may wrap around the JSON. It does NOT validate
// WhatsApp limits — call Message.Validate on each result for that.
func ParseMessages(s string) ([]Message, error) {
	cleaned := stripCodeFence(strings.TrimSpace(s))

	var batch wireBatch
	if err := json.Unmarshal([]byte(cleaned), &batch); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if len(batch.Messages) == 0 {
		return nil, fmt.Errorf("no messages in batch (expected a non-empty \"messages\" array)")
	}

	msgs := make([]Message, 0, len(batch.Messages))
	for i, wm := range batch.Messages {
		m, err := wm.toMessage()
		if err != nil {
			return nil, fmt.Errorf("messages[%d]: %w", i, err)
		}
		msgs = append(msgs, m)
	}
	return msgs, nil
}

func (wm wireMessage) toMessage() (Message, error) {
	switch Type(wm.Type) {
	case TypeText:
		return Message{Type: TypeText, Body: wm.Body}, nil
	case TypeImage:
		return Message{Type: TypeImage, ImageLink: wm.ImageLink, ImageCaption: wm.ImageCaption}, nil
	case TypeButtons:
		btns := make([]Button, len(wm.Buttons))
		for i, b := range wm.Buttons {
			btns[i] = Button{ID: b.ID, Title: b.Title}
		}
		return Message{Type: TypeButtons, BodyText: wm.BodyText, Buttons: btns}, nil
	case TypeList:
		secs := make([]Section, len(wm.Sections))
		for i, s := range wm.Sections {
			rows := make([]Row, len(s.Rows))
			for j, r := range s.Rows {
				rows[j] = Row{ID: r.ID, Title: r.Title, Description: r.Description}
			}
			secs[i] = Section{Title: s.Title, Rows: rows}
		}
		return Message{Type: TypeList, BodyText: wm.BodyText, ListCTA: wm.ListCTA, Sections: secs}, nil
	case TypeTemplate:
		return Message{Type: TypeTemplate, TemplateName: wm.Name}, nil
	case TypeNotify:
		// Intent is normalised at the boundary so a creative model value ("very
		// high", "Hot") degrades to unclassified instead of failing the reply.
		m := Message{Type: TypeNotify, Note: wm.Note, Kind: strings.ToLower(strings.TrimSpace(wm.Kind)), Intent: NormalizeIntent(wm.Intent)}
		if m.Kind == NotifyUnanswered {
			// Either field alone is enough: each backs the other so a terse model
			// output still records the question and passes Validate.
			m.Question = strings.TrimSpace(wm.Question)
			if m.Question == "" {
				m.Question = strings.TrimSpace(wm.Note)
			}
			if strings.TrimSpace(m.Note) == "" {
				m.Note = m.Question
			}
		}
		return m, nil
	case TypeCatalogue:
		return Message{Type: TypeCatalogue, Category: wm.Category}, nil
	case TypeCategories:
		return Message{Type: TypeCategories}, nil
	case TypeProduct:
		return Message{Type: TypeProduct, ProductName: wm.Name}, nil
	default:
		return Message{}, fmt.Errorf("unknown type %q (use text|buttons|list|template|product|catalogue|categories)", wm.Type)
	}
}

// stripCodeFence removes a leading ```json / ``` and trailing ``` if present.
func stripCodeFence(s string) string {
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimPrefix(s, "json")
	s = strings.TrimPrefix(s, "JSON")
	if i := strings.LastIndex(s, "```"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// FormatInstructions returns the contract appended to a bot's system prompt so
// the generator emits valid JSON the first time (fewer correction round-trips =
// faster). The limits embedded here mirror Validate().
func FormatInstructions() string {
	return fmt.Sprintf(`OUTPUT FORMAT (STRICT):
Respond with ONLY a JSON object, no prose, no code fences:
{"messages": [ <one or more message objects> ]}

Each message object has a "type" and the fields for that type (all limits are in CHARACTERS —
a Hindi letter or an emoji counts as one; keep button/row titles to 1-3 short words in any language):
- text:    {"type":"text","body":"..."}                      // body <= %d characters
- buttons: {"type":"buttons","body_text":"...","buttons":[{"id":"unique_id","title":"..."}]}
           // 1-%d buttons; title <= %d characters; ids unique
- list:    {"type":"list","body_text":"...","list_cta":"...","sections":[{"title":"...","rows":[{"id":"unique_id","title":"...","description":"..."}]}]}
           // cta <= %d characters; <= %d rows TOTAL; row title <= %d characters; description <= %d characters; ids unique
- product: {"type":"product","name":"<exact product name>"}
           // shows that ONE product's REAL photo + price from the catalogue (server-substituted).
- catalogue:{"type":"catalogue"}  OR  {"type":"catalogue","category":"<category name>"}
           // shows the product catalogue as a tappable list (server-substituted). Add an
           // optional "category" to show ONLY that category's items.
- categories:{"type":"categories"}
           // shows the list of product CATEGORIES to tap (server-substituted). Use this to let
           // a customer "browse by category" when the catalogue is large / has many categories.
- template:{"type":"template","name":"<template_name>"}
           // send a PRE-WRITTEN template by name, EXACTLY as written (see AVAILABLE TEMPLATES).
           // Prefer this for fixed content like prices/menus so wording stays exact.
- notify:  {"type":"notify","kind":"order"|"enquiry","intent":"none"|"low"|"medium"|"high","note":"<one clear sentence for staff>"}
           // NOT shown to the customer — it captures the lead/order for the staff dashboard.
           // Emit kind:"order" when an order is placed. Emit kind:"enquiry" whenever EITHER:
           // (1) BUYING/BOOKING signal — a price/availability ask on a specific item, a
           //     quantity, a delivery request or address, a booking/slot request, or a
           //     "can I get / do you have / can you deliver / is X available"; OR
           // (2) NEEDS A HUMAN — a question you could not answer that is
           //     ABOUT this business's own products/services/orders (a real customer need, e.g. "is
           //     the blue one in stock?") — but for a business FACT you don't know (policy,
           //     timing, facility, fee, location…) use kind:"unanswered" below, and for an
           //     unhappy customer use kind:"complaint" below.
           // Emit it EVEN WHEN you also answer this turn: put your normal reply AND the notify
           // in the SAME "messages" array so a helpful answer never swallows the lead or issue.
           // Do NOT fire an enquiry for: browsing/chitchat you handled with no buying signal
           // and no problem ("what do you sell?", "your timings?", "ok", "thanks"); an
           // off-topic / general-knowledge / curiosity question (e.g. who runs the business,
           // small talk) EVEN IF you could not answer it; or a lone "?" / emoji / greeting /
           // one-word / unclear message you handled or gracefully deflected.
           // "note" MUST be a full readable sentence saying what the customer wants — include
           // the product/service, quantity and any location or deadline they mentioned
           // (e.g. "New order: 2 cotton sarees to Pune" / "Asking bulk price for 200 wedding
           // cards, needs them by Friday"). NEVER a bare number, product code or fragment.
           // "intent" = how close this customer is to buying:
           //   "high" = ready to buy/book now: asked to order/book, requested payment/slot,
           //            OR asked a price PLUS any second signal — a quantity, a delivery
           //            date/place, an address, "can I get", or they shared details then
           //            went quiet before confirming
           //   "medium" = a bare price/availability ask about one SPECIFIC item, nothing more
           //   "low" = browsing / general questions
           //   "none" = no buying signal (support, complaint, wrong number, FYI)
           // Examples: "Price of the red saree?" → medium · "Price of the red saree, need 2
           // by Friday" → high · "What do you sell?" → low
- notify (complaint): {"type":"notify","kind":"complaint","intent":"none","note":"<one sentence for staff: what went wrong + what the customer wants>"}
           // NOT shown to the customer. Emit it for an UNHAPPY customer: something went wrong
           // (late/damaged/wrong order, poor service, a broken facility, rude staff, an overcharge),
           // a refund/return/compensation demand, or an angry message. Use it INSTEAD of
           // kind:"enquiry" for that turn. In the SAME "messages" array, apologise warmly and say
           // the team has been told and will sort it out — never promise a refund or compensation.
           // e.g. "My order arrived damaged" / "AC not working, I want a refund" → complaint.
- notify (unanswered): {"type":"notify","kind":"unanswered","question":"<the customer's question as a short English question>","note":"<one sentence for staff>"}
           // NOT shown to the customer. Emit it when the customer asks about a detail of THIS
           // business (a policy, timing, facility, fee, location, distance, what's included,
           // e.g. "Is smoking allowed in rooms?", "Do you have parking?") and the answer is NOT
           // in your instructions, BUSINESS FACTS, templates or catalogue. NEVER guess or invent
           // it. In the SAME "messages" array, reply honestly in the customer's language that you
           // will check with the team and get back to them (e.g. "Let me check that with the team
           // and get back to you shortly 🙏"), then carry on helping with anything you DO know.
           // Use this INSTEAD of kind:"enquiry" for such a question. Not for off-topic or
           // general-knowledge questions, small talk, or things you already answered.

Rules:
- IMPORTANT — be interactive: whenever you present choices, options, a menu, services,
  time slots, or anything the user should pick from, you MUST use an interactive "list"
  (for 4+ options) or "buttons" (for 1-3 options). NEVER write a numbered text list like
  "1. ... 2. ... reply with the number" — interactive messages are tappable and are far
  better UX. Give every option a stable "id" (e.g. "svc_haircut") and a short title.
- To show a product or its PHOTO, use "product" (one item) or "catalogue" (all items).
  NEVER output an image URL and NEVER invent links — only the catalogue has real images;
  a made-up URL will fail to send. Use "text" only for prose with no options to pick.
- Split long answers into multiple short message objects instead of one huge text block.
- Keep messages WhatsApp-friendly and concise.`,
		MaxTextBody, MaxButtons, MaxButtonTitle, MaxListButton, MaxListRows, MaxRowTitle, MaxRowDesc)
}
