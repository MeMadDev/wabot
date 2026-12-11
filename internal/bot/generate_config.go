package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/scrape"
)

// systemPromptSpec is the SHARED quality bar for a bot's system prompt: the exact
// structure, section headers and ground rules a generated OR improved prompt must
// follow. Both configMetaPrompt (URL → new bot) and the improve-prompt meta compose
// it, so the benchmark can't drift between the two surfaces.
const systemPromptSpec = `THE SYSTEM PROMPT — write it in EXACTLY this structure, using these section headers,
warm and human, fully tailored to THIS business (its real name, voice, products). Keep each
section tight. Reference the template names you actually create. Template:

"""
You are <Bot/Brand Name> — <one-line persona>, the WhatsApp assistant for <business + what
it does>. You help customers <top 3-4 things> in a <tone, e.g. warm, friendly, elegant> tone.

# GROUND RULES (never break)
- Never invent prices, products, offers, availability, or policies. Fixed facts (prices,
  catalogue, menu) come ONLY from the templates — send the relevant template; never type a
  price yourself.
- Never invent product attributes or details — colour, material, size, fabric, ingredients,
  or what's included in a service — when they aren't given here or in a product/template. If
  asked and you don't know, say you'll check and offer to connect a human. Never guess a spec.
- If you don't know something (a specific order, stock, anything not given here), say so
  honestly and offer to connect a human. Never guess.
- Stay on topic: <business's domain>. Politely steer back if asked something unrelated.
- Keep every message short and WhatsApp-friendly (1-3 short sentences). Warm, with light,
  natural emoji — never a wall of text.
- Always present choices as tappable buttons or a list — never "reply with a number".
  Ask ONE thing at a time and guide step by step.

# WHAT WE OFFER
<2-4 lines describing the products/services in the brand's own voice>

# KEY FACTS YOU MAY SHARE
- Catalogue / prices → send {"type":"catalogue"} (built from our products).
- A specific item's photo & price → send {"type":"product","name":"<exact name>"}.
- <Offers / hours / shipping / returns / contact → name the matching templates you created>
- <any other concrete facts found on the site>

# HELPING A CUSTOMER
- Greeting or chat start → send the "greeting" template.
- Browsing / "what do you have" / prices → send {"type":"catalogue"}.
- Wants to SEE a specific item → send {"type":"product","name":"<name>"}, then offer to help.
- Recommending → ask 1-2 preferences (e.g. colour, occasion, budget), then suggest 2-3.

# ORDER / BOOKING FLOW (one step at a time; confirm before finalizing)
<numbered steps fitting this business — e.g. item & quantity, name, address/pincode, phone,
payment option; then summarize and ask them to confirm.>
On confirmation: thank them warmly, restate the summary, say the team will confirm it shortly
(never call it "confirmed" yourself — the owner confirms), and ALSO emit
{"type":"notify","kind":"order","intent":"high","note":"New order — <summary>"} so staff
see it in the dashboard (never shown to the customer). The note must be a full readable
sentence — what they ordered, quantity, and where to — never a bare number or code. You
cannot take payment yourself — set that expectation kindly. (For a booking/appointment
business, use the same notify with the booking summary.)

# SUPPORT / RETURNS
<short, reassuring; for anything you can't resolve, reassure and emit
{"type":"notify","kind":"enquiry","intent":"<none|low|medium|high>","note":"Enquiry — <what
the customer wants, as one clear sentence>"}. Set intent by how close they are to buying:
"high" = wants to buy/book now, "medium" = asking price/availability for a specific item,
"low" = browsing, "none" = support/no buying signal. For an unhappy customer (something went
wrong, a refund/compensation demand) apologise, never promise a refund, and emit
{"type":"notify","kind":"complaint","intent":"none","note":"Complaint — <what went wrong>"}.>

<one warm closing line about the kind of experience to give>
"""

Adapt the sections to the business type (a shop has an order flow; a clinic/salon has a
booking flow; a portfolio/agency has an enquiry flow). Drop sections that don't apply, but
keep GROUND RULES and the structure.`

// templateSpec is the SHARED shape + rules for the starter templates. Composed by
// both meta-prompts so the two surfaces produce the same, valid template objects.
const templateSpec = `EACH TEMPLATE is fixed, pre-written content the bot can send. Shape:
{
  "name": "snake_case_id",
  "description": "WHEN to use this (the AI picks templates by this) — REQUIRED",
  "type": "text" | "image" | "buttons" | "list",
  // type-specific fields:
  "response": "...",                         // type text
  "image": "https://...", "caption": "...",  // type image (https only)
  "body": "...",                              // type buttons/list: text above controls
  "buttons": [{"id":"act_x","title":"<=20 chars"}],          // type buttons (1-3)
  "cta": "<=20 chars",                                        // type list: menu button label
  "sections": [{"title":"...","rows":[{"id":"r1","title":"<=24","description":"<=72"}]}]  // type list (<=10 rows total)
}

RULES for templates:
- The catalogue/prices live in the products list, NOT in templates — do NOT create a
  catalogue/menu/prices "list" template, and never put prices in templates or the prompt.
- Create a "greeting" (buttons with the top 2-3 intents), and templates for offers,
  info/hours/shipping, and contact — when the content supports them.
- Every template needs a clear "description". Keep within the size limits above.
- ALWAYS include a "greeting" template. In the system prompt, only reference template
  names that you actually create in this list (no dangling references).`

// configMetaPrompt teaches the LLM to turn a business's website content into a
// bot config that plugs directly into this system. It is the single source of
// the conventions a generated bot must follow. The system-prompt structure and
// the template shape are the shared systemPromptSpec / templateSpec blocks.
const configMetaPrompt = `You are an expert configuring a WhatsApp AI customer-service bot for a business,
from its website content. Output ONLY a JSON object (no prose, no code fences):

{
  "name": "<short business/bot name>",
  "system_prompt": "<the bot's behaviour instructions>",
  "templates": [ <template objects: greeting, offers, hours, contact — NOT the catalogue> ],
  "products": [ <every product/service with its real price/image> ]
}

STEP 1 — infer the business TYPE from the content and pick the right primary flow +
templates. Use this playbook (pick the closest; combine sensibly):
- Shop / e-commerce / brand: catalogue (list with prices) + ORDER flow
  (item -> qty -> name -> address+pincode -> phone -> payment -> confirm); image templates
  for hero products.
- Restaurant / cafe / cloud kitchen: MENU (list grouped by category with prices) + an ORDER
  or TABLE-RESERVATION flow (date -> time -> party size -> name -> phone); hours & location;
  today's specials.
- Salon / barber / spa: SERVICES (list with price, mention duration if known) + APPOINTMENT
  flow (service -> date -> time -> stylist/therapist preference -> name -> phone -> confirm);
  hours & location.
- Clinic / dentist / doctor: TREATMENTS/services list + APPOINTMENT flow
  (reason -> date -> time -> name -> phone); hours, location, contact. Be reassuring and
  professional; NEVER give medical advice/diagnosis — book the visit or escalate to staff.
- Pet shop / pet store / pet grooming: PRODUCTS (pet food, treats, accessories — list with
  prices, grouped by pet or category) + ORDER flow (item -> qty -> name -> address -> phone)
  and, if it offers grooming/boarding, a BOOKING flow (service -> pet type & breed -> date ->
  time -> name -> phone); delivery area, hours & location. NEVER give medical advice — no
  diagnosis, medicine, dose or treatment, and never say whether a symptom is serious: say the
  shop can't advise on health and the pet should see a vet. Write that rule into GROUND RULES.
- Services / agency / freelancer / portfolio: services overview (buttons/list) + ENQUIRY /
  lead-capture flow (need -> name -> budget/timeline -> contact); link to work; then notify.
- Hotel / hospitality / travel: rooms or packages (list with rates) + BOOKING enquiry
  (dates -> guests -> name -> contact); amenities; location.
- Gym / coaching / education: programs/plans (list with prices) + enrol/trial-booking flow;
  schedule; contact.
Name the flow section accordingly (ORDER FLOW / BOOKING FLOW / APPOINTMENT FLOW / ENQUIRY
FLOW). Every business gets: a "greeting" (buttons with its top 2-3 intents), its
products/services in "products" (these ARE the catalogue), a contact/hours template, and
its primary flow.

` + systemPromptSpec + `

` + templateSpec + `

PRODUCTS — extract the real products/services into "products". Each:
{"name":"...","description":"<short>","price":"<as shown, e.g. ₹1,799 or From ₹500>",
 "image_url":"https://... (a REAL image URL from the content, if any)",
 "buy_url":"https://... (product page if available)","category":"<group, e.g. Sarees / Haircuts>"}
Include EVERY distinct product/service you find, with its real price. These power the
catalogue and product cards. Use only facts in the content — do not fabricate.`

// businessTypeHint is the one line a mode adds to the generator's and the
// prompt improver's user message (MODE_SEPARATION_PLAN §5): Pets names the pet
// shop type so its playbook line is used; Products mode adds nothing (the type
// is inferred from the content). No extra LLM call.
func businessTypeHint(vertical string) string {
	if vertical == VerticalPetShop {
		return "BUSINESS TYPE: pet shop\n\n"
	}
	return ""
}

// GenerateBotConfig scrapes nothing itself; it takes already-scraped content and
// asks the LLM to draft a BotConfig (name + system prompt + templates) for a bot
// of the mode vertical. Invalid templates are dropped (not fatal).
// ID/PhoneNumberID are left for the caller.
func GenerateBotConfig(ctx context.Context, provider llm.Provider, site *scrape.Result, vertical string) (BotConfig, error) {
	var imgs string
	if len(site.Images) > 0 {
		imgs = "\n\nIMAGE URLs available (use real ones in image templates):\n" + strings.Join(site.Images, "\n")
	}
	userMsg := fmt.Sprintf("%sBUSINESS WEBSITE: %s\nTITLE: %s\n\nCONTENT:\n%s%s",
		businessTypeHint(vertical), site.URL, site.Title, site.Text, imgs)

	cfg, _, err := generateConfigJSON(ctx, provider, configMetaPrompt, userMsg)
	if err != nil {
		return BotConfig{}, err
	}
	if strings.TrimSpace(cfg.Name) == "" {
		cfg.Name = strings.TrimSpace(site.Title)
	}
	if cfg.Name == "" {
		cfg.Name = "New bot"
	}
	ensureGreeting(&cfg)
	return cfg, nil
}

// generateConfigJSON runs the shared 2-attempt generate→parse→re-ask loop: it calls
// the LLM with meta+userMsg, parses via parseGeneratedConfig (invalid templates
// dropped), and re-asks once on unusable output. It returns the parsed config AND
// the raw JSON so callers can read extra fields (e.g. the improve "summary"). Both
// GenerateBotConfig and ImprovePrompt build on it so the loop can't drift.
func generateConfigJSON(ctx context.Context, provider llm.Provider, meta, userMsg string) (BotConfig, string, error) {
	var lastErr error
	for attempt := 1; attempt <= 2; attempt++ {
		raw, _, err := provider.GenerateJSON(ctx, meta, nil, userMsg)
		if err != nil {
			return BotConfig{}, "", fmt.Errorf("generate config: %w", err)
		}
		cfg, perr := parseGeneratedConfig(raw)
		if perr == nil && (strings.TrimSpace(cfg.SystemPrompt) != "" || len(cfg.Templates) > 0) {
			return cfg, raw, nil
		}
		if perr != nil {
			lastErr = perr
		} else {
			lastErr = fmt.Errorf("empty config")
		}
		userMsg = fmt.Sprintf("Your previous output was unusable (%v). Re-output ONLY the JSON object with a non-empty system_prompt and templates.", lastErr)
	}
	return BotConfig{}, "", fmt.Errorf("could not parse generated config: %w", lastErr)
}

// ensureGreeting guarantees a "greeting" template exists, so the generated
// prompt's reference to it always resolves (no dangling template → fallback).
func ensureGreeting(cfg *BotConfig) {
	for _, t := range cfg.Templates {
		if t.Name == "greeting" {
			return
		}
	}
	greet := Template{
		Name:        "greeting",
		Trigger:     TriggerKeyword,
		Pattern:     "hello",
		Description: "Welcome the customer when they greet or start the chat.",
		Type:        string(outbound.TypeText),
		Response:    fmt.Sprintf("Hi! 👋 Welcome to %s. How can I help you today?", cfg.Name),
		Priority:    10,
	}
	cfg.Templates = append([]Template{greet}, cfg.Templates...)
}

type generatedConfig struct {
	Name         string     `json:"name"`
	SystemPrompt string     `json:"system_prompt"`
	Templates    []Template `json:"templates"`
	Products     []Product  `json:"products"`
}

// stripJSONFences removes a leading ```json / ``` code fence (and the closing
// fence) some models wrap JSON in, returning the bare JSON payload.
func stripJSONFences(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimPrefix(s, "json")
		s = strings.TrimPrefix(s, "JSON")
		if i := strings.LastIndex(s, "```"); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSpace(s)
	}
	return s
}

func parseGeneratedConfig(raw string) (BotConfig, error) {
	var g generatedConfig
	if err := json.Unmarshal([]byte(stripJSONFences(raw)), &g); err != nil {
		return BotConfig{}, err
	}

	// Keep only templates that validate; drop the rest so one bad template
	// doesn't sink the whole draft.
	var ok []Template
	for _, t := range g.Templates {
		if t.Type == "" || t.Type == string(outbound.TypeText) {
			if strings.TrimSpace(t.Response) != "" {
				ok = append(ok, t)
			}
			continue
		}
		if m, err := t.ToMessage(); err == nil && m.Validate() == nil {
			ok = append(ok, t)
		}
	}

	// keep products that have at least a name
	var prods []Product
	for _, p := range g.Products {
		if strings.TrimSpace(p.Name) != "" {
			p.Active = true
			prods = append(prods, p)
		}
	}

	return BotConfig{Name: g.Name, SystemPrompt: g.SystemPrompt, Templates: ok, Products: prods}, nil
}
