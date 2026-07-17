package bot

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/scrape"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// fallbackReply is sent when the generator can't produce a valid reply after
// the correction loop, so the user is never left hanging.
const fallbackReply = "Sorry, I'm having a little trouble right now 🙏 Let me connect you with a teammate who can help."

// Channel identifiers persisted on the `messages` table (and used for dedup +
// the inbox view). The WhatsApp path uses ChannelWhatsApp; the public link/widget
// uses "web". A second inbound channel (Instagram) adds its own constant here and
// reuses the generic HandleInbound core.
const (
	ChannelWhatsApp  = "whatsapp"
	ChannelInstagram = "instagram"
)

// Inbound is a channel-neutral inbound message: the minimum the reply engine
// needs, with no transport-specific fields. The WhatsApp adapter maps a
// whatsapp.ParsedMessage onto it; a future Instagram adapter maps its own
// payload onto it. SenderID is the conversation peer (reply target / history
// key); MessageID is the upstream id used to dedup provider retries ("" when the
// channel has no dedup id).
type Inbound struct {
	SenderID    string // conversation peer (reply target, history key)
	SenderName  string // peer profile name, if known
	Body        string // text content (or interactive reply title)
	MessageID   string // upstream message id for retry dedup ("" if none)
	Interactive bool   // a button/list tap (routed to the LLM, not templates)
}

// InboundSender delivers one outbound message for a channel and returns the
// upstream message id to persist with it (so later delivery/read status updates
// match back). It is the only transport-specific seam in the inbound core: the
// WhatsApp adapter wires media upload + whatsapp.Client.SendAs; other channels
// supply their own. Returning a non-nil error skips persisting that one message
// (the core continues with the rest).
type InboundSender func(ctx context.Context, m outbound.Message) (messageID string, err error)

// Processor turns an inbound message into one or more typed replies (template
// or LLM) and sends them. It is deliberately decoupled from HTTP so it can
// later run behind a job queue (River) without changes.
// TokenProvider returns a bot's own (decrypted) WhatsApp token, or "" to use the
// global token. PostgresStore implements it; file mode passes nil.
type TokenProvider interface {
	BotAccessToken(botID string) (string, error)
}

type Processor struct {
	registry *Registry
	llm      llm.Provider
	sender   *whatsapp.Client
	convos   ConvoLog
	products ProductLister // nil in file mode
	tokens   TokenProvider // nil in file mode (always global token)
	log      *slog.Logger
}

// Sender exposes the WhatsApp client for non-messaging API operations (e.g.
// Marketing template management). The token is passed per call, so sharing the
// stateless client is safe; may be nil in file/dev mode.
func (p *Processor) Sender() *whatsapp.Client { return p.sender }

// NewProcessor wires the dependencies needed to handle a message. products and
// tokens may be nil (file mode has no product catalogue or per-bot tokens).
func NewProcessor(reg *Registry, provider llm.Provider, sender *whatsapp.Client, convos ConvoLog, products ProductLister, tokens TokenProvider, log *slog.Logger) *Processor {
	return &Processor{registry: reg, llm: provider, sender: sender, convos: convos, products: products, tokens: tokens, log: log}
}

// botToken resolves the bot's own WhatsApp token, or "" to fall back to the
// global token. A lookup error is logged and treated as "use global".
func (p *Processor) botToken(botID string) string {
	if p.tokens == nil {
		return ""
	}
	tok, err := p.tokens.BotAccessToken(botID)
	if err != nil {
		p.log.Error("load per-bot token failed, using global", "bot", botID, "error", err)
		return ""
	}
	return tok
}

// UpdateStatus records a delivery/read status update from a Meta status webhook,
// including the failure reason when status == "failed".
func (p *Processor) UpdateStatus(waMessageID, status, reason string) {
	p.convos.UpdateStatus(waMessageID, status, reason)
}

// GenerateConfig scrapes a business URL and drafts a bot config (name, prompt,
// templates) using the LLM. The result is a draft for the user to review/save.
func (p *Processor) GenerateConfig(ctx context.Context, url string) (BotConfig, error) {
	site, err := scrape.Site(ctx, url)
	if err != nil {
		return BotConfig{}, err
	}
	return GenerateBotConfig(ctx, p.llm, site)
}

// ManualReply sends a staff-written text to a customer, records it, and marks
// the conversation handled. Used by the dashboard conversation panel.
func (p *Processor) ManualReply(ctx context.Context, botID, phoneNumberID, to, text string) error {
	wamid, err := p.sender.SendAs(ctx, p.botToken(botID), phoneNumberID, to, outbound.Text(text))
	if err != nil {
		return err
	}
	p.convos.RecordOutbound(botID, to, text, wamid, ChannelWhatsApp)
	p.convos.SetHandled(botID, to)
	return nil
}

// Handle processes a single inbound WhatsApp message end to end. It is now a thin
// adapter over the channel-generic HandleInbound core: it resolves the bot by the
// receiving phone_number_id, maps the WhatsApp parsed message onto the neutral
// Inbound, and supplies a WhatsApp-specific sender (media upload + SendAs). All
// shared logic — dedup, the reply engine, notify/sendable split, persistence —
// lives in HandleInbound, which Instagram (a later ticket) reuses unchanged.
func (p *Processor) Handle(ctx context.Context, msg whatsapp.ParsedMessage) {
	b := p.registry.Lookup(msg.PhoneNumberID)
	if b == nil {
		p.log.Warn("no bot for phone_number_id", "phone_number_id", msg.PhoneNumberID)
		return
	}

	// WhatsApp send: upload image bytes ourselves (with a browser User-Agent) so
	// Meta needn't fetch the URL — hotlink/UA-protected CDNs 404 Meta's fetcher
	// even when the link works in a browser. On any upload failure (unreachable,
	// webp, too big), fall back to the caption as text so the message still
	// delivers consistently. Then SendAs as the bot's number. The token is
	// resolved lazily on first send (so a disabled/deduped message — which never
	// reaches send — costs no token lookup, matching the prior ordering). send is
	// invoked sequentially from one goroutine, so no synchronisation is needed.
	var token string
	tokenLoaded := false
	send := func(ctx context.Context, m outbound.Message) (string, error) {
		if !tokenLoaded {
			token, tokenLoaded = p.botToken(b.ID), true
		}
		if m.Type == outbound.TypeImage && m.ImageLink != "" && m.ImageID == "" {
			if id, uerr := p.sender.UploadMediaFromURL(ctx, token, msg.PhoneNumberID, m.ImageLink); uerr == nil {
				m.ImageLink, m.ImageID = "", id
			} else {
				p.log.Warn("media upload failed, sending caption as text", "error", uerr, "url", m.ImageLink, "to", msg.From)
				if strings.TrimSpace(m.ImageCaption) != "" {
					m = outbound.Text(m.ImageCaption)
				}
			}
		}
		return p.sender.SendAs(ctx, token, msg.PhoneNumberID, msg.From, m)
	}

	p.HandleInbound(ctx, b, Inbound{
		SenderID:    msg.From,
		SenderName:  msg.Name,
		Body:        msg.Body,
		MessageID:   msg.MessageID,
		Interactive: msg.Interactive,
	}, ChannelWhatsApp, send)
}

// HandleInbound is the channel-generic inbound core. It dedupes provider retries,
// runs the reply engine, splits staff-notify signals (flagged, never sent) from
// customer-visible messages, sends each visible message via the channel's `send`
// callback, and persists inbound + outbound on `channel`. The only
// transport-specific concern — how a message is actually delivered — is injected
// as `send`; everything here is identical across channels. The WhatsApp adapter
// (Handle) and a future Instagram adapter both call this.
func (p *Processor) HandleInbound(ctx context.Context, b *Bot, in Inbound, channel string, send InboundSender) {
	start := time.Now()
	if b.Disabled {
		p.log.Info("bot disabled, ignoring message", "bot", b.Name, "channel", channel, "from", in.SenderID)
		return
	}

	// Dedupe provider retries: a redelivered message has the same id, so we skip
	// re-processing (otherwise the user gets duplicate replies).
	if !p.convos.RecordInbound(b.ID, in.SenderID, in.Body, in.MessageID, channel) {
		p.log.Info("duplicate inbound, skipping", "bot", b.Name, "channel", channel, "from", in.SenderID, "msgid", in.MessageID)
		return
	}

	replies, source := p.reply(ctx, b, in)
	if len(replies) == 0 {
		p.log.Warn("no reply produced, skipping send", "bot", b.Name, "channel", channel, "from", in.SenderID)
		return
	}

	// Separate staff-notify signals (flag the conversation, never sent to the
	// customer) from messages we actually send.
	var sendable []outbound.Message
	for _, m := range replies {
		if m.Type == outbound.TypeNotify {
			note := staffNote(m.Note, in.Body)
			p.convos.Flag(b.ID, in.SenderID, m.Kind, note, m.Intent)
			p.log.Info("event flagged for staff", "bot", b.Name, "channel", channel, "from", in.SenderID, "kind", m.Kind, "note", note, "intent", m.Intent)
			continue
		}
		sendable = append(sendable, m)
	}

	types := make([]string, 0, len(sendable))
	for _, m := range sendable {
		msgID, err := send(ctx, m)
		if err != nil {
			// One bad part shouldn't abort the rest (e.g. a transient send error).
			p.log.Error("send failed", "error", err, "channel", channel, "type", m.Type, "to", in.SenderID)
			continue
		}
		// Store each sent message individually with its upstream id so delivery/read
		// status webhooks can be matched back to it.
		p.convos.RecordOutbound(b.ID, in.SenderID, transcript([]outbound.Message{m}), msgID, channel)
		types = append(types, string(m.Type))
	}
	p.log.Info("replied", "bot", b.Name, "channel", channel, "from", in.SenderID, "source", source, "types", types, "ms", time.Since(start).Milliseconds())
}

// reply resolves the bot's response for one inbound message, pulling conversation
// context from the persisted history and recording token usage. It delegates the
// actual generation to the channel-agnostic Reply core, so it is itself
// channel-neutral.
func (p *Processor) reply(ctx context.Context, b *Bot, in Inbound) ([]outbound.Message, string) {
	history := p.convos.History(b.ID, in.SenderID)
	// History already includes the just-recorded user message as its last item;
	// pass the prior turns as context and the latest message separately.
	var prior []llm.Message
	if len(history) > 0 {
		prior = history[:len(history)-1]
	}
	msgs, source, tokens := p.Reply(ctx, b, in.Body, in.Interactive, prior)
	if tokens > 0 {
		p.convos.AddUsage(b.ID, tokens)
	}
	return msgs, source
}

// loadCatalogue returns the products the bot should reference. Phase F.5:
// products are workspace-owned (one shared catalogue across WhatsApp, Website,
// Instagram), so it reads by the bot's workspace when one is set; it falls back
// to the legacy bot-scoped query for bots without a workspace (file/dev mode).
func (p *Processor) loadCatalogue(b *Bot) []Product {
	if p.products == nil {
		return nil
	}
	if wl, ok := p.products.(ProductWorkspaceLister); ok && b.WorkspaceID != "" {
		prods, _ := wl.ListProductsByWorkspace(b.WorkspaceID)
		return prods
	}
	prods, _ := p.products.ListProducts(b.ID)
	return prods
}

// Reply produces the typed replies for one user message WITHOUT sending or
// persisting anything. It is channel-agnostic — both the WhatsApp path and the
// in-app test chat call it. `prior` is the conversation context (oldest first),
// `body` the latest user message. Templates are matched first (cheap, exact);
// otherwise the validated LLM loop runs. On failure a safe fallback is returned
// so the user is never left hanging. Returns (messages, source, tokensUsed) —
// the caller decides whether to record usage.
func (p *Processor) Reply(ctx context.Context, b *Bot, body string, interactive bool, prior []llm.Message) ([]outbound.Message, string, int) {
	// Button/list taps are mid-conversation choices — let the LLM advance the
	// flow with full history instead of re-matching keyword templates (which
	// loops, e.g. tapping "Book a slot" would re-trigger a "book" template).
	if !interactive {
		if t, ok := b.MatchTemplate(body); ok {
			m, err := t.ToMessage()
			if err != nil {
				p.log.Error("template to message failed", "error", err, "template", t.Name)
			} else {
				return []outbound.Message{m}, "template:" + t.Name, 0
			}
		}
	}

	// Load the catalogue (Postgres only) — the AI references it and the server
	// substitutes the exact catalogue/cards (no hallucinated prices).
	prods := p.loadCatalogue(b)

	// Give the AI the template catalog + product catalogue so it can reference
	// them by name; the server substitutes exact content.
	systemPrompt := b.SystemPrompt + b.templateCatalog() + productInstructions(prods)

	msgs, tokens, err := generateValidated(ctx, p.llm, p.log, systemPrompt, prior, body)
	if err != nil {
		p.log.Error("validated generation failed, using fallback", "error", err, "bot", b.Name)
		return []outbound.Message{outbound.Text(fallbackReply)}, "fallback", tokens
	}
	msgs = dropRawImages(msgs, p.log)
	msgs = b.expandTemplates(msgs, p.log)
	msgs = expandProducts(msgs, prods, p.log)
	if len(msgs) == 0 {
		return []outbound.Message{outbound.Text(fallbackReply)}, "fallback", tokens
	}
	return msgs, "llm", tokens
}

// PublicReply handles one message from the public link/widget for the given web
// session. It persists the turn on the "web" channel (so it shows in the inbox),
// runs the reply engine, records usage, and returns the typed replies + tokens
// used. It never sends to WhatsApp. The caller enforces the public guardrails
// (enabled flag, rate limit, daily cap) before calling this.
func (p *Processor) PublicReply(ctx context.Context, b *Bot, sessionID, body string) ([]outbound.Message, int) {
	peer := "web:" + sessionID
	p.convos.RecordInbound(b.ID, peer, body, "", "web")
	history := p.convos.History(b.ID, peer)
	var prior []llm.Message
	if len(history) > 0 {
		prior = history[:len(history)-1]
	}
	msgs, _, tokens := p.Reply(ctx, b, body, false, prior)
	if tokens > 0 {
		p.convos.AddUsage(b.ID, tokens)
	}
	// Split internal notify signals (flag for staff, NEVER returned to the public
	// visitor) from the customer-visible messages.
	visible := make([]outbound.Message, 0, len(msgs))
	for _, m := range msgs {
		if m.Type == outbound.TypeNotify {
			p.convos.Flag(b.ID, peer, m.Kind, staffNote(m.Note, body), m.Intent)
			continue
		}
		p.convos.RecordOutbound(b.ID, peer, transcript([]outbound.Message{m}), "", "web")
		visible = append(visible, m)
	}
	return visible, tokens
}

// staffNote guarantees the enquiry/order summary the owner sees is readable.
// The model occasionally emits a bare fragment as the notify note (a quantity
// like "223", a product code, one word); a note that thin tells the owner
// nothing, so we fall back to quoting the customer's own message — always
// meaningful, and never invented.
func staffNote(note, customerMsg string) string {
	note = strings.TrimSpace(note)
	digitsOnly := note != "" && strings.IndexFunc(note, func(r rune) bool {
		return !(r >= '0' && r <= '9') && !strings.ContainsRune(" .,#-x×", r)
	}) < 0
	if len([]rune(note)) >= 8 && !digitsOnly {
		return note
	}
	msg := strings.TrimSpace(customerMsg)
	if msg == "" {
		if note != "" {
			return note
		}
		return "New enquiry"
	}
	if r := []rune(msg); len(r) > 140 {
		msg = string(r[:140]) + "…"
	}
	return `Customer said: "` + msg + `"`
}

// TestReply runs the bot's reply engine for the in-app test chat: it addresses
// the bot by ID, uses client-supplied history (ephemeral — nothing is persisted
// to the inbox), and returns the typed replies. It never sends to WhatsApp, and
// works even for a bot that has no WhatsApp number connected or is disabled.
//
// Test-chat tokens are deliberately NOT added to the bot's usage counter: the
// dashboard Tokens/Cost reflect real customer traffic, so owner testing doesn't
// inflate a bot's reported running cost.
func (p *Processor) TestReply(ctx context.Context, botID string, prior []llm.Message, body string, interactive bool) ([]outbound.Message, error) {
	b := p.registry.ByID(botID)
	if b == nil {
		return nil, fmt.Errorf("bot %q not found", botID)
	}
	msgs, _, _ := p.Reply(ctx, b, body, interactive, prior)
	return msgs, nil
}

// TestReplyFor is TestReply but driven by an already-loaded config instead of a
// registry lookup. The authed test chat has already fetched + authorized the bot,
// so this never returns "bot not found" due to a stale registry (e.g. right after
// creation, or during a deploy when the instance serving the message rebuilt its
// registry at a different time than the one that handled the create).
func (p *Processor) TestReplyFor(ctx context.Context, cfg BotConfig, prior []llm.Message, body string, interactive bool) ([]outbound.Message, error) {
	msgs, _, _ := p.Reply(ctx, cfg.toBot(), body, interactive, prior)
	return msgs, nil
}

// dropRawImages removes raw image messages emitted directly by the LLM. The
// model has no real image URLs — it hallucinates them (which 404 on send) — so
// product photos must go through product/catalogue/template indirection, which
// substitute the catalogue's real image. Runs BEFORE template/product expansion
// so legitimately expanded images are unaffected.
func dropRawImages(msgs []outbound.Message, log *slog.Logger) []outbound.Message {
	out := make([]outbound.Message, 0, len(msgs))
	for _, m := range msgs {
		if m.Type == outbound.TypeImage {
			log.Warn("dropping LLM-emitted raw image (must use product/catalogue)", "link", m.ImageLink)
			continue
		}
		out = append(out, m)
	}
	return out
}

// transcript flattens a batch of outbound messages to plain text for storing in
// conversation history (so the model has context of what it already said).
func transcript(msgs []outbound.Message) string {
	parts := make([]string, 0, len(msgs))
	for _, m := range msgs {
		switch m.Type {
		case outbound.TypeText:
			parts = append(parts, m.Body)
		case outbound.TypeImage:
			if m.ImageCaption != "" {
				parts = append(parts, m.ImageCaption)
			} else {
				parts = append(parts, "[image]")
			}
		case outbound.TypeButtons:
			opts := make([]string, len(m.Buttons))
			for i, b := range m.Buttons {
				opts[i] = b.Title
			}
			parts = append(parts, m.BodyText+" [options: "+strings.Join(opts, ", ")+"]")
		case outbound.TypeList:
			var opts []string
			for _, s := range m.Sections {
				for _, r := range s.Rows {
					opts = append(opts, r.Title)
				}
			}
			parts = append(parts, m.BodyText+" [options: "+strings.Join(opts, ", ")+"]")
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}
