package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/knowledge"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/scrape"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// fallbackReply is sent when the generator can't produce a valid reply after
// the correction loop, so the user is never left hanging.
const fallbackReply = "Sorry, I'm having a little trouble right now 🙏 Let me connect you with a teammate who can help."

// sourceFallback is the reply source when the customer got fallbackReply.
const sourceFallback = "fallback"

// fallbackNote is the needs-reply note for a customer who got fallbackReply.
func fallbackNote(aiErr error, customerMsg string) string {
	reason := "The bot couldn't answer — customer is waiting."
	if errors.Is(aiErr, llm.ErrProviderUnavailable) {
		reason = "AI was unavailable — customer is waiting."
	}
	return reason + " " + staffNote("", customerMsg)
}

// recoveryPromptSuffix is appended to the system prompt for the ONE plain-text
// recovery pass that runs when the model's reply expanded down to nothing the
// customer can see (an AI reference to a since-deleted template or an unknown
// product, or a raw image — all dropped by the expand pipeline). It deliberately
// withholds the template and product vocabulary so the model can't re-reference
// the very indirection that just vanished; it must answer in plain words.
const recoveryPromptSuffix = "\n\nIMPORTANT: reply in plain, warm text only — do NOT use any template, product card, catalogue, or image; they are unavailable. Answer the customer's message directly."

// optOutConfirm is the one-time acknowledgement sent when a contact texts a STOP
// keyword and is unsubscribed from promotional messages.
const optOutConfirm = "You're unsubscribed — you won't get any more promotional messages from us. Reply anytime if you need help. 🙏"

// mediaAckTemplate is the deterministic acknowledgement for an inbound media
// message (%s = the human-readable kind, e.g. "voice note"). We don't process
// media in v1, so a human is flagged and the customer is never left on read.
const mediaAckTemplate = "Thanks — got your %s 🙏 A team member will take a look and reply here shortly."

// pauseTimeout bounds a per-conversation staff pause when the workspace's own
// window can't be read (file mode, degraded lookup): after a human takes over a
// thread (a manual reply, or the pause toggle) the bot stays silent, but a pause
// older than the window auto-resumes so a forgotten thread never goes dark
// forever. Workspaces customise the window via pause_resume_minutes.
const pauseTimeout = DefaultPauseResumeMinutes * time.Minute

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
	Body        string // text content (interactive reply title, or a media placeholder)
	MessageID   string // upstream message id for retry dedup ("" if none)
	Interactive bool   // a button/list tap (routed to the LLM, not templates)
	// InteractiveID is the id of the tapped button/list row ("" for text/media or
	// a channel with no interactive ids). It carries stateless routing keys (e.g. a
	// catalogue "See more" cursor) the catalogueMoreGate decodes without any
	// server-side session. Instagram leaves it empty (no behaviour change there).
	InteractiveID string
	// MediaKind is the human-readable kind of a non-text inbound ("voice note",
	// "photo", …), empty for a normal text/interactive message. When set, the core
	// sends a deterministic ack + flags for staff instead of calling the LLM.
	MediaKind string
	// ReplyToID is the upstream id of the message this one replies to ("" if
	// none): WhatsApp sets it on every button/list tap.
	ReplyToID string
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

// ProfileResolver upserts the spine profile (customer_profiles) for a channel
// identity, folding in a newly observed name/email without overwriting one
// already on file (see applyProfileMerge). PostgresStore implements it; nil in
// file mode (profile linkage skipped).
type ProfileResolver interface {
	ResolveProfile(wsID, rawPhone, email, name, channel string) (Profile, error)
}

type Processor struct {
	registry   *Registry
	llm        llm.Provider
	sender     *whatsapp.Client
	convos     ConvoLog
	products   ProductLister         // nil in file mode
	tokens     TokenProvider         // nil in file mode (always global token)
	optOut     marketing.OptOutStore // nil in file mode (STOP → opt-out skipped)
	profiles   ProfileResolver       // nil in file mode (spine name linkage skipped)
	quota      SendQuota             // nil => unmetered (file mode); see SetSendQuota
	prices     PriceSource           // nil => code defaults for {{price.*}} tokens
	knowledge  knowledge.Store       // nil => no owner facts in the prompt, unanswered questions not recorded
	priceCache priceCache
	log        *slog.Logger
}

// SetSendQuota attaches the WhatsApp plan + monthly-allowance gate. nil (file
// mode, tests) leaves every send unmetered.
func (p *Processor) SetSendQuota(q SendQuota) { p.quota = q }

// allowanceFor loads a workspace's allowance. ok=false means "unmetered": no
// quota store, no workspace, or a lookup error — failing OPEN, so a database blip
// never silences a paying business's bot.
func (p *Processor) allowanceFor(wsID string) (Allowance, bool) {
	if p.quota == nil || wsID == "" {
		return Allowance{}, false
	}
	a, err := p.quota.WhatsAppAllowance(wsID)
	if err != nil {
		p.log.Error("whatsapp allowance lookup failed, allowing send", "workspace", wsID, "error", err)
		return Allowance{}, false
	}
	return a, true
}

// CheckWhatsAppSend returns nil when the workspace may send n more real WhatsApp
// messages now, else ErrWhatsAppNotLive or ErrMessageLimitReached.
func (p *Processor) CheckWhatsAppSend(wsID string, n int) error {
	a, ok := p.allowanceFor(wsID)
	if !ok {
		return nil
	}
	return a.Check(n)
}

// RecordWhatsAppSends counts n successful real sends toward the monthly allowance.
func (p *Processor) RecordWhatsAppSends(wsID string, n int) {
	if p.quota == nil || wsID == "" || n <= 0 {
		return
	}
	if err := p.quota.RecordWhatsAppSends(wsID, n); err != nil {
		p.log.Error("record whatsapp usage failed", "workspace", wsID, "n", n, "error", err)
	}
}

// workspaceOf returns the bot's workspace ("" when unknown — then unmetered).
func (p *Processor) workspaceOf(botID string) string {
	if p.registry == nil {
		return ""
	}
	if b := p.registry.ByID(botID); b != nil {
		return b.WorkspaceID
	}
	return ""
}

// meterWhatsApp wraps a send so every real message is checked against the
// plan + allowance and counted on success. The returned error is the gate's
// verdict for the FIRST message (nil = may reply).
func (p *Processor) meterWhatsApp(b *Bot, send InboundSender) (InboundSender, error) {
	a, ok := p.allowanceFor(b.WorkspaceID)
	if !ok {
		return send, nil
	}
	verdict := a.Check(1)
	return func(ctx context.Context, m outbound.Message) (string, error) {
		if err := a.Check(1); err != nil {
			return "", err
		}
		id, err := send(ctx, m)
		if err == nil {
			a.Used++
			p.RecordWhatsAppSends(b.WorkspaceID, 1)
		}
		return id, err
	}, verdict
}

// Sender exposes the WhatsApp client for non-messaging API operations (e.g.
// Marketing template management). The token is passed per call, so sharing the
// stateless client is safe; may be nil in file/dev mode.
func (p *Processor) Sender() *whatsapp.Client { return p.sender }

// NewProcessor wires the dependencies needed to handle a message. products,
// tokens, optOut, and profiles may be nil (file mode has no product catalogue,
// per-bot tokens, marketing contact store, or customer spine).
func NewProcessor(reg *Registry, provider llm.Provider, sender *whatsapp.Client, convos ConvoLog, products ProductLister, tokens TokenProvider, optOut marketing.OptOutStore, profiles ProfileResolver, log *slog.Logger) *Processor {
	return &Processor{registry: reg, llm: provider, sender: sender, convos: convos, products: products, tokens: tokens, optOut: optOut, profiles: profiles, log: log}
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

// ErrChannelNotReplyable is returned by ManualReply when the conversation peer is
// not reachable over WhatsApp — a public web-widget visitor ("web:") or an
// Instagram DM thread ("ig:"). Staff can't send to these from the WhatsApp reply
// path, so we detect it BEFORE any SendAs call (no Meta request is made, avoiding
// a misleading 502). The HTTP handler maps this to 409 with honest copy.
var ErrChannelNotReplyable = errors.New("conversation channel is not replyable from here")

// ErrWhatsAppNotConnected is returned by ManualReply / ManualReplyMedia when the bot
// has no WhatsApp number connected (empty phone_number_id). Detected before any Graph
// call so staff get an actionable 409 instead of a generic 502 from Meta.
var ErrWhatsAppNotConnected = errors.New("bot has no WhatsApp number connected")

// HasWhatsAppNumber reports whether a phone_number_id is a real connected number —
// not empty and not a seed placeholder ("REPLACE_…" in bots/*.yaml). Mirrors
// isWhatsAppConnected in web/lib/api.ts.
func HasWhatsAppNumber(phoneNumberID string) bool {
	id := strings.TrimSpace(phoneNumberID)
	return id != "" && !strings.HasPrefix(id, "REPLACE_")
}

// ManualReply sends a staff-written text to a customer, records it, marks the
// conversation handled, and pauses the bot on that thread (staff took over — the
// AI stays silent until it auto-resumes or staff resume it). Used by the dashboard
// conversation panel. Peers on a non-WhatsApp channel (web widget, Instagram DM)
// short-circuit with ErrChannelNotReplyable — there is no WhatsApp destination to
// send to.
func (p *Processor) ManualReply(ctx context.Context, botID, phoneNumberID, to, text string) error {
	if strings.HasPrefix(to, "web:") || strings.HasPrefix(to, "ig:") {
		return ErrChannelNotReplyable
	}
	wamid, err := p.sendMetered(ctx, botID, phoneNumberID, to, outbound.Text(text))
	if err != nil {
		return err
	}
	p.convos.RecordOutbound(botID, to, text, wamid, ChannelWhatsApp)
	p.convos.SetHandled(botID, to)
	// Staff replied by hand — pause the bot on this thread so it doesn't answer over
	// the human. Best-effort: the reply already succeeded, so a pause-write failure
	// is logged, not surfaced (the workspace's auto-resume window clears it regardless).
	if err := p.convos.SetPaused(botID, to, true); err != nil {
		p.log.Error("pause on manual reply failed", "bot", botID, "to", to, "error", err)
	}
	return nil
}

// sendMetered sends one free-form message from the bot's number: plan + monthly
// allowance gated before the send and counted after it (every staff-initiated send).
func (p *Processor) sendMetered(ctx context.Context, botID, phoneNumberID, to string, msg outbound.Message) (string, error) {
	if !HasWhatsAppNumber(phoneNumberID) {
		return "", ErrWhatsAppNotConnected
	}
	wsID := p.workspaceOf(botID)
	if err := p.CheckWhatsAppSend(wsID, 1); err != nil {
		return "", err
	}
	wamid, err := p.sender.SendAs(ctx, p.botToken(botID), phoneNumberID, to, msg)
	if err != nil {
		return "", err
	}
	p.RecordWhatsAppSends(wsID, 1)
	return wamid, nil
}

// Media kinds a staff member can send from the inbox, mirroring the messages
// media_type enum (” text | image | document). The image caption is optional;
// documents carry no caption in v1.
const (
	MediaKindImage    = "image"
	MediaKindDocument = "document"
)

// ManualReplyMedia sends a staff-uploaded image or PDF (already stored at `url`, a
// public https link we host) to a customer, records it with its media metadata,
// marks the conversation handled, and pauses the bot on that thread — exactly like
// ManualReply, but for a media bubble. The file is delivered by LINK (WhatsApp
// fetches our stored copy), so no media-id upload is needed. Non-WhatsApp peers
// (web widget, Instagram DM) short-circuit with ErrChannelNotReplyable.
func (p *Processor) ManualReplyMedia(ctx context.Context, botID, phoneNumberID, to, kind, url, filename string, size int64, mime, caption string) error {
	if strings.HasPrefix(to, "web:") || strings.HasPrefix(to, "ig:") {
		return ErrChannelNotReplyable
	}
	var msg outbound.Message
	var body string
	switch kind {
	case MediaKindImage:
		// body carries the real caption (empty when none) — the panel derives the
		// bubble + contacts-list preview from media_type + media_name, not a placeholder.
		msg = outbound.Image(url, caption)
		body = caption
	case MediaKindDocument:
		msg = outbound.Document(url, filename, "") // no document caption in v1
		body = ""
	default:
		return fmt.Errorf("unsupported media kind %q", kind)
	}
	wamid, err := p.sendMetered(ctx, botID, phoneNumberID, to, msg)
	if err != nil {
		return err
	}
	p.convos.RecordOutboundMedia(botID, to, body, wamid, ChannelWhatsApp, kind, url, filename, mime, size)
	p.convos.SetHandled(botID, to)
	if err := p.convos.SetPaused(botID, to, true); err != nil {
		p.log.Error("pause on manual media reply failed", "bot", botID, "to", to, "error", err)
	}
	return nil
}

// Handle processes a single inbound WhatsApp message end to end. It is now a thin
// adapter over the channel-generic HandleInbound core: it resolves the bot by the
// receiving phone_number_id, maps the WhatsApp parsed message onto the neutral
// Inbound, and supplies a WhatsApp-specific sender (media upload + SendAs). All
// shared logic — dedup, the reply engine, notify/sendable split, persistence —
// lives in HandleInbound, which Instagram (a later ticket) reuses unchanged.
func (p *Processor) Handle(ctx context.Context, msg whatsapp.ParsedMessage) {
	// Template quick-reply taps are only routed for the pet shop's own buttons;
	// every other one is dropped unprocessed, as before they were parsed at all.
	if msg.TemplateReply && !strings.HasPrefix(msg.InteractiveID, petshop.ButtonPrefix) {
		return
	}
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
		SenderID:      msg.From,
		SenderName:    msg.Name,
		Body:          msg.Body,
		MessageID:     msg.MessageID,
		Interactive:   msg.Interactive,
		InteractiveID: msg.InteractiveID,
		MediaKind:     msg.MediaKind,
		ReplyToID:     msg.ReplyToID,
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

	// Campaign attribution (best-effort, resolved BEFORE the dedup insert so the
	// stamp rides the same round trip — messages later consumed by the pause/media
	// gates are stamped too, because they count as replies). A Meta retry pays one
	// wasted SELECT; the on-conflict dedup means it can never double-stamp.
	campaignID := p.campaignAttribution(b, in, channel)

	// Dedupe provider retries: a redelivered message has the same id, so we skip
	// re-processing (otherwise the user gets duplicate replies).
	if !p.convos.RecordInbound(b.ID, in.SenderID, in.Body, in.MessageID, channel, campaignID) {
		p.log.Info("duplicate inbound, skipping", "bot", b.Name, "channel", channel, "from", in.SenderID, "msgid", in.MessageID)
		return
	}

	// Friendly customer name: fold the WhatsApp push name into the spine profile.
	// Best-effort and side-effect-safe — ResolveProfile only fills a blank name
	// (never overwrites one already on file from orders/import/reviews), so this
	// can never clobber better data with a noisier display name.
	p.resolveCustomerName(b, in, channel)

	// Plan + monthly allowance: every real WhatsApp send below goes through the
	// metered sender (checked, then counted). gateErr is the verdict for this turn.
	var gateErr error
	if channel == ChannelWhatsApp {
		send, gateErr = p.meterWhatsApp(b, send)
	}

	// Marketing opt-out: a WhatsApp "STOP" (English/Hindi) auto-unsubscribes the
	// sender and confirms it, never reaching the AI. Kept first so opt-out (a
	// compliance duty) fires even on a paused thread. Return-early + side-effect-safe.
	if p.handleStopKeyword(ctx, b, in, channel, send) {
		return
	}

	// Pet shop reminders-consent button (pet:* ids only; inert elsewhere). Before
	// the plan gate, like STOP: a customer's "Stop reminders" is always honoured.
	if p.petConsentGate(ctx, b, in, channel, send) {
		return
	}

	// Not live, or this month's messages are used up: no real reply (and no LLM
	// spend). The message is surfaced to the owner as needs-reply with the reason,
	// so they see a customer is waiting. The opt-out above still ran — compliance
	// doesn't depend on the plan.
	if gateErr != nil {
		p.convos.Flag(b.ID, in.SenderID, "enquiry", notAnsweredNote(gateErr)+" "+staffNote("", in.Body), "", campaignID)
		p.log.Warn("not replying: whatsapp plan gate", "bot", b.Name, "from", in.SenderID, "reason", gateErr.Error())
		return
	}

	// Per-conversation pause: while a human owns this thread the bot stays silent
	// (no LLM, no auto-reply, no media ack) so the customer isn't answered twice.
	// Placed BEFORE the media gate so a photo/voice note on a paused thread doesn't
	// trigger the automated ack over the human takeover. An expired pause returns
	// false here and continues to the media gate below. Return-early + side-effect-
	// safe — any store error falls through to the normal reply, never blocking the
	// live bot.
	if p.pauseGate(b, in, channel, campaignID) {
		return
	}

	// Inbound media (voice note, photo, …): acknowledged deterministically and
	// flagged for staff, never sent to the LLM (which can't read it).
	if p.handleInboundMedia(ctx, b, in, channel, campaignID, send) {
		return
	}

	// Catalogue "See more" tap: paged entirely in code from the cursor encoded in
	// the row id (0 LLM tokens). Runs after the dedup insert so a Meta retry is
	// already skipped above; a non-cursor tap falls through to the reply engine.
	if p.catalogueMoreGate(ctx, b, in, channel, send) {
		return
	}

	replies, source, aiErr := p.reply(ctx, b, in)
	if len(replies) == 0 {
		p.log.Warn("no reply produced, skipping send", "bot", b.Name, "channel", channel, "from", in.SenderID)
		return
	}

	// Separate staff-notify signals (flag the conversation, never sent to the
	// customer) from messages we actually send.
	var sendable []outbound.Message
	flagged := false
	for _, m := range replies {
		if m.Type == outbound.TypeNotify {
			p.flagNotify(b, in.SenderID, channel, m, in.Body, campaignID)
			flagged = true
			continue
		}
		sendable = append(sendable, m)
	}
	// The holding reply promises a teammate, so the owner must see the customer
	// is waiting (once — a notify above already flagged this turn).
	if source == sourceFallback && !flagged {
		p.convos.Flag(b.ID, in.SenderID, "enquiry", fallbackNote(aiErr, in.Body), "", campaignID)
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

// resolveCustomerName folds a WhatsApp push name into the spine profile
// (customer_profiles), so the CRM shows a human name instead of a bare phone
// number wherever it joins the profile in. WhatsApp-only (channel-generic
// callers like Instagram resolve their own phone-less identity separately),
// skipped when there's no name to add, no workspace, or no profile store
// (file mode). Best-effort: any error is logged and swallowed — a spine
// linkage failure must never block or alter the reply.
func (p *Processor) resolveCustomerName(b *Bot, in Inbound, channel string) {
	if channel != ChannelWhatsApp || b.WorkspaceID == "" || p.profiles == nil {
		return
	}
	name := strings.TrimSpace(in.SenderName)
	if name == "" {
		return
	}
	prof, err := p.profiles.ResolveProfile(b.WorkspaceID, in.SenderID, "", name, channel)
	if err != nil {
		p.log.Warn("resolve customer name failed", "bot", b.Name, "error", err)
		return
	}
	// Link this conversation's messages to the profile (G6): without it only the
	// one-time backfill ever set messages.customer_profile_id, so every message
	// since went missing from the Customers view and the Brain's inputs.
	if l, ok := p.profiles.(conversationLinker); ok && prof.ID != "" {
		if err := l.LinkConversationProfile(b.ID, in.SenderID, prof.ID); err != nil {
			p.log.Warn("link conversation to customer profile failed", "bot", b.Name, "error", err)
		}
	}
	// The customer wrote to this bot, so they are a customer of the bot's mode.
	if t, ok := p.profiles.(profileModeTagger); ok && prof.ID != "" {
		if err := t.TouchProfileVertical(b.WorkspaceID, prof.ID, b.Vertical); err != nil {
			p.log.Warn("tag customer profile with mode failed", "bot", b.Name, "error", err)
		}
	}
}

// profileModeTagger records a profile's membership of a mode
// (customer_profile_verticals). Optional: PostgresStore implements it.
type profileModeTagger interface {
	TouchProfileVertical(wsID, profileID, vertical string) error
}

// conversationLinker stamps a conversation's not-yet-linked messages with the
// customer's spine profile — the live counterpart of the one-time backfill.
// Optional: PostgresStore implements it; file mode and test fakes needn't.
type conversationLinker interface {
	LinkConversationProfile(botID, waID, profileID string) error
}

// handleStopKeyword auto-unsubscribes a WhatsApp sender who texts a STOP keyword
// (English/Hindi/Hinglish) from promotional messages and returns true when the
// message was fully handled, so the caller must NOT fall through to the AI. It is
// deliberately conservative: any precondition miss or non-fatal error returns
// false so a normal reply is never swallowed. WhatsApp-only, workspace-scoped, and
// skipped in file mode (p.optOut nil). Idempotent — an already opted_out contact
// is acknowledged silently, never re-confirmed.
func (p *Processor) handleStopKeyword(ctx context.Context, b *Bot, in Inbound, channel string, send InboundSender) bool {
	if channel != ChannelWhatsApp || b.WorkspaceID == "" || p.optOut == nil {
		return false
	}
	if !isWholeMessageStop(in) {
		return false
	}
	phone := marketing.NormalizePhone(in.SenderID)
	if phone == "" {
		return false // unparseable sender — let the normal engine handle it
	}
	status, _, err := p.optOut.MarketingOptInStatus(b.WorkspaceID, phone)
	if err != nil {
		p.log.Error("marketing opt-out status lookup failed", "bot", b.Name, "error", err)
		return false // a lookup error must never swallow a normal reply
	}
	if status == string(marketing.OptedOut) {
		p.revokeScheduledOnOptOut(ctx, b, phone)
		p.log.Info("stop keyword from already-opted-out contact, no re-confirm", "bot", b.Name, "from", in.SenderID)
		return true
	}
	if err := p.optOut.SetMarketingOptOut(b.WorkspaceID, phone, in.SenderName); err != nil {
		p.log.Error("marketing opt-out write failed", "bot", b.Name, "error", err)
		return false // couldn't record it — fall through rather than lie to the user
	}
	p.revokeScheduledOnOptOut(ctx, b, phone)
	if msgID, serr := send(ctx, outbound.Text(optOutConfirm)); serr != nil {
		p.log.Error("opt-out confirm send failed", "error", serr, "to", in.SenderID)
	} else {
		p.convos.RecordOutbound(b.ID, in.SenderID, optOutConfirm, msgID, channel)
	}
	p.log.Info("marketing opt-out recorded via whatsapp stop", "bot", b.Name, "from", in.SenderID)
	return true
}

// scheduledOptOutRevoker is the optional pet-shop side of a WhatsApp STOP
// (PostgresStore implements it): revoke reminders consent + cancel open
// scheduled messages. A no-op for workspaces without the pet shop vertical.
type scheduledOptOutRevoker interface {
	RevokeOnWhatsAppOptOut(ctx context.Context, wsID, phone string) (int, error)
}

// revokeScheduledOnOptOut runs after the opt-out is recorded (also for an
// already-opted-out contact, so a consent granted since is still revoked). Its
// errors are logged only — the STOP reply is never affected.
func (p *Processor) revokeScheduledOnOptOut(ctx context.Context, b *Bot, phone string) {
	r, ok := p.optOut.(scheduledOptOutRevoker)
	if !ok {
		return
	}
	n, err := r.RevokeOnWhatsAppOptOut(ctx, b.WorkspaceID, phone)
	if err != nil {
		p.log.Error("revoke scheduled messages on opt-out failed", "bot", b.Name, "error", err)
		return
	}
	if n > 0 {
		p.log.Info("scheduled messages cancelled on opt-out", "bot", b.Name, "count", n)
	}
}

// isWholeMessageStop reports whether this inbound is a whole free-text STOP
// message. An interactive tap's Body is the button/list-row TITLE (a common
// label like "Cancel"), so it never counts — treating it as STOP would silently
// opt the customer out and swallow the tap, mirroring the interactive-skip
// generateReply applies to template matching. Shared by the opt-out handler and the
// campaign-attribution guard so the interactive exemption can't drift.
func isWholeMessageStop(in Inbound) bool {
	return !in.Interactive && marketing.IsStopKeyword(in.Body)
}

// campaignAttribution resolves the last-touch marketing campaign for one inbound
// message — pure-code eligibility guards first, so an ineligible message costs
// zero queries. Only real WhatsApp traffic in a workspace qualifies; a whole-
// message STOP is never engagement (checked against the pure keyword set, so it
// holds even when the later opt-out write fails and falls through). Best-effort
// by contract: file mode (no CampaignAttributor) and any resolver miss return
// "" — attribution can never block a live reply.
func (p *Processor) campaignAttribution(b *Bot, in Inbound, channel string) string {
	if channel != ChannelWhatsApp || b.WorkspaceID == "" {
		return ""
	}
	if isWholeMessageStop(in) {
		return ""
	}
	attr, ok := p.convos.(CampaignAttributor)
	if !ok {
		return ""
	}
	phone := marketing.NormalizePhone(in.SenderID)
	if phone == "" {
		return ""
	}
	return attr.ResolveCampaignAttribution(b.WorkspaceID, phone)
}

// handleInboundMedia acknowledges a non-text inbound (voice note, photo, …) with a
// single deterministic message, flags the thread for a human, and returns true so
// the caller does NOT invoke the LLM on media it can't read. Returns false for a
// normal text message. Idempotency comes for free from RecordInbound's dedup.
func (p *Processor) handleInboundMedia(ctx context.Context, b *Bot, in Inbound, channel, campaignID string, send InboundSender) bool {
	if in.MediaKind == "" {
		return false
	}
	p.convos.Flag(b.ID, in.SenderID, "enquiry", "Customer sent a "+in.MediaKind, "", campaignID)
	ack := fmt.Sprintf(mediaAckTemplate, in.MediaKind)
	if msgID, err := send(ctx, outbound.Text(ack)); err != nil {
		p.log.Error("media ack send failed", "error", err, "channel", channel, "to", in.SenderID)
	} else {
		p.convos.RecordOutbound(b.ID, in.SenderID, ack, msgID, channel)
	}
	p.log.Info("inbound media acknowledged", "bot", b.Name, "channel", channel, "kind", in.MediaKind, "from", in.SenderID)
	return true
}

// catalogueMoreGate handles a catalogue "See more" tap deterministically: it
// decodes the next-offset+category cursor from the tapped row id, rebuilds the
// next catalogue page from the live catalogue, sends it, and records it — spending
// ZERO LLM tokens (the old flow re-sent the same first 10 via the model). Returns
// true when the tap was a cursor (fully handled); a normal tap / text message has
// no cursor id and returns false so the caller falls through to the reply engine.
// When the catalogue has emptied out (nothing left to page) it returns false so
// the LLM answers instead of the customer getting silence.
func (p *Processor) catalogueMoreGate(ctx context.Context, b *Bot, in Inbound, channel string, send InboundSender) bool {
	offset, category, ok := parseCatMoreID(in.InteractiveID)
	if !ok {
		return false
	}
	page, built := buildCataloguePage(p.loadCatalogue(b), category, offset)
	if !built {
		return false // catalogue emptied since the list was sent — let the LLM reply
	}
	if msgID, err := send(ctx, page); err != nil {
		p.log.Error("catalogue page send failed", "error", err, "channel", channel, "to", in.SenderID)
	} else {
		p.convos.RecordOutbound(b.ID, in.SenderID, transcript([]outbound.Message{page}), msgID, channel)
		p.log.Info("catalogue page sent", "bot", b.Name, "channel", channel, "from", in.SenderID, "offset", offset, "category", category)
	}
	return true
}

// pauseGate suppresses the AI reply while a human owns this WhatsApp thread. It
// returns true only when the message is fully handled by the pause (flagged for
// staff, never sent to the LLM), so the caller must NOT fall through to the reply
// engine. WhatsApp-only and side-effect-safe: a non-WhatsApp channel, a nil store
// (file mode), or any lookup error returns false so a normal reply is never
// swallowed — a store failure can't block the live bot. A pause older than the
// workspace's auto-resume window (pause_resume_minutes, checked at expiry time so
// a settings change applies to already-paused threads; pauseTimeout when the
// store reports no window) auto-resumes (clears the flag) and then replies
// normally.
func (p *Processor) pauseGate(b *Bot, in Inbound, channel, campaignID string) bool {
	if channel != ChannelWhatsApp || p.convos == nil {
		return false
	}
	st, err := p.convos.IsPaused(b.ID, in.SenderID)
	if err != nil {
		p.log.Error("conversation pause lookup failed, replying anyway", "bot", b.Name, "error", err)
		return false
	}
	if !st.Paused {
		return false
	}
	window := pauseTimeout
	if st.ResumeMinutes > 0 {
		window = time.Duration(st.ResumeMinutes) * time.Minute
	}
	if time.Since(st.Since) > window {
		if err := p.convos.SetPaused(b.ID, in.SenderID, false); err != nil {
			p.log.Error("auto-resume failed, replying anyway", "bot", b.Name, "error", err)
		}
		p.log.Info("conversation pause expired, auto-resuming", "bot", b.Name, "from", in.SenderID)
		return false
	}
	// Still paused: surface the new message for the human who owns the thread and
	// stay silent (the LLM is never called). The campaign stamp still lands —
	// intent stays "" so the contact counts as Replied, not a Lead.
	p.convos.Flag(b.ID, in.SenderID, "enquiry", staffNote("", in.Body), "", campaignID)
	p.log.Info("conversation paused, bot staying silent", "bot", b.Name, "from", in.SenderID)
	return true
}

// ConversationPaused reports whether staff paused the bot on this thread and, if
// so, when — for the CRM thread header. Nil-safe (nil processor or file-mode store)
// and error-tolerant: a missing store or a lookup error reads as not-paused.
func (p *Processor) ConversationPaused(botID, waID string) (bool, time.Time) {
	if p == nil || p.convos == nil {
		return false, time.Time{}
	}
	st, err := p.convos.IsPaused(botID, waID)
	if err != nil {
		p.log.Error("read conversation pause failed", "bot", botID, "error", err)
		return false, time.Time{}
	}
	return st.Paused, st.Since
}

// SetConversationPaused pauses/resumes the bot for one thread (the staff take-over
// toggle). Nil-safe (nil processor or file mode): a no-op.
func (p *Processor) SetConversationPaused(botID, waID string, paused bool) error {
	if p == nil || p.convos == nil {
		return nil
	}
	return p.convos.SetPaused(botID, waID, paused)
}

// reply resolves the bot's response for one inbound message, pulling conversation
// context from the persisted history and recording token usage. It delegates the
// actual generation to the channel-agnostic Reply core, so it is itself
// channel-neutral.
func (p *Processor) reply(ctx context.Context, b *Bot, in Inbound) ([]outbound.Message, string, error) {
	history := p.convos.History(b.ID, in.SenderID)
	// History already includes the just-recorded user message as its last item;
	// pass the prior turns as context and the latest message separately.
	var prior []llm.Message
	if len(history) > 0 {
		prior = history[:len(history)-1]
	}
	msgs, source, tokens, err := p.generateReply(ctx, b, in.Body, in.Interactive, prior)
	if tokens > 0 {
		p.convos.AddUsage(b.ID, tokens)
	}
	return msgs, source, err
}

// loadCatalogue returns the products the bot should reference. Phase F.5:
// products are workspace-owned (one shared catalogue across WhatsApp, Website,
// Instagram), so it reads by the bot's workspace when one is set, in the BOT's
// mode (never the workspace's active one: a hotel bot in a Pets workspace keeps
// its rooms); it falls back to the legacy bot-scoped query for bots without a
// workspace (file/dev mode).
func (p *Processor) loadCatalogue(b *Bot) []Product {
	if p.products == nil {
		return nil
	}
	if wl, ok := p.products.(ProductWorkspaceLister); ok && b.WorkspaceID != "" {
		prods, _ := wl.ListProductsByWorkspace(b.WorkspaceID, b.Vertical)
		return prods
	}
	prods, _ := p.products.ListProducts(b.ID)
	return prods
}

// generateReply produces the typed replies for one user message WITHOUT sending
// or persisting anything. It is channel-agnostic — the WhatsApp path, the web
// channel and the in-app test chat all call it. `prior` is the conversation
// context (oldest first), `body` the latest user message. Templates are matched
// first (cheap, exact); otherwise the validated LLM loop runs. On failure a safe
// fallback is returned so the user is never left hanging. Returns (messages,
// source, tokensUsed, err) — err is the generation error behind a fallback (nil
// when the reply is real, or when the fallback came from an empty expansion);
// the caller decides whether to record usage.
func (p *Processor) generateReply(ctx context.Context, b *Bot, body string, interactive bool, prior []llm.Message) ([]outbound.Message, string, int, error) {
	// Live prices: fill {{price.*}} tokens from the admin price book (Meera).
	b = p.withPrices(b)
	// Button/list taps are mid-conversation choices — let the LLM advance the
	// flow with full history instead of re-matching keyword templates (which
	// loops, e.g. tapping "Book a slot" would re-trigger a "book" template).
	if !interactive {
		if t, ok := b.MatchTemplate(body); ok {
			m, err := t.ToMessage()
			if err != nil {
				p.log.Error("template to message failed", "error", err, "template", t.Name)
			} else {
				return []outbound.Message{m}, "template:" + t.Name, 0, nil
			}
		}
	}

	// Load the catalogue (Postgres only) — the AI references it and the server
	// substitutes the exact catalogue/cards (no hallucinated prices).
	prods := p.loadCatalogue(b)

	// Give the AI the template catalog + product catalogue so it can reference
	// them by name; the server substitutes exact content.
	facts := p.loadFacts(b)
	systemPrompt := b.SystemPrompt + knowledge.PromptSection(facts) + b.templateCatalog() + productInstructions(prods)

	msgs, tokens, err := generateValidated(ctx, p.llm, p.log, systemPrompt+replyGuidance(time.Now(), b.SelfServe, verticalFor(b)), prior, body)
	if err != nil {
		p.log.Error("validated generation failed, using fallback", "error", err, "bot", b.Name)
		return []outbound.Message{outbound.Text(fallbackReply)}, sourceFallback, tokens, err
	}
	msgs = dropRawImages(msgs, p.log)
	msgs = b.expandTemplates(msgs, p.log)
	msgs = expandProducts(msgs, prods, p.log)
	// Deterministic backstop: strip any verbatim ai_notes span the model may have
	// been coaxed into echoing (prompt-injection extraction) before it can reach a
	// customer. Runs against the same catalogue used for expansion; 0 tokens.
	msgs = scrubAINotes(msgs, prods)

	// A `notify` is an internal staff signal (flagged, never sent), so a batch that
	// expanded down to notify-only — or to nothing — leaves the customer with no
	// visible reply. This happens when the AI references a template/product that has
	// since been deleted, or emits a raw image (all dropped above). Recover ONCE in
	// plain-text-only mode before resorting to the fallback, so a stale prompt
	// reference never surfaces to the customer as an error. Bounded: recovery runs at
	// most once; a still-empty result falls back.
	source := "llm"
	if !hasVisibleMessage(msgs) && hasUnanswered(msgs) {
		// The model rightly didn't guess but forgot to tell the customer — say so honestly.
		msgs = append(msgs, outbound.Text(honestCheckReplyFor(body)))
		source = "unanswered"
	}
	if !hasVisibleMessage(msgs) {
		recovered, rtokens := p.recoverPlainText(ctx, b, facts, prior, body)
		tokens += rtokens
		msgs = append(msgs, recovered...)
		source = "recovery"
	}
	if !hasVisibleMessage(msgs) {
		// Still nothing the customer can see — send the safe fallback (any surviving
		// notify still flags staff) so the customer is never left hanging.
		return append(msgs, outbound.Text(fallbackReply)), sourceFallback, tokens, nil
	}
	return msgs, source, tokens, nil
}

// hasVisibleMessage reports whether the batch contains at least one
// customer-visible message. A notify is an internal staff signal (flagged, never
// sent to WhatsApp), so a notify-only or empty batch has nothing for the customer.
func hasVisibleMessage(msgs []outbound.Message) bool {
	for _, m := range msgs {
		if m.Type != outbound.TypeNotify {
			return true
		}
	}
	return false
}

// dropNotify strips notify messages from a batch. Applied to the recovery pass's
// output so that — when the primary batch already emitted a notify (preserved by
// the caller) — a second notify from recovery can't double-flag staff for the same
// customer turn. Recovery only ever needs to contribute the visible text reply.
func dropNotify(msgs []outbound.Message) []outbound.Message {
	out := make([]outbound.Message, 0, len(msgs))
	for _, m := range msgs {
		if m.Type != outbound.TypeNotify {
			out = append(out, m)
		}
	}
	return out
}

// recoverPlainText makes ONE last-ditch generation pass in plain-text-only mode
// when the primary reply expanded to nothing the customer can see. It reuses the
// same validate/expand pipeline for safety, but omits the template catalog and
// product instructions (recoveryPromptSuffix) so the model isn't handed the
// vocabulary it just failed to resolve — and passes no products to expandProducts
// so any indirection it emits anyway is stripped rather than resurrected. Returns
// the recovered (customer-visible or empty) messages + tokens used; a generation
// error yields no messages and the caller falls back.
func (p *Processor) recoverPlainText(ctx context.Context, b *Bot, facts []knowledge.Fact, prior []llm.Message, body string) ([]outbound.Message, int) {
	msgs, tokens, err := generateValidated(ctx, p.llm, p.log, b.SystemPrompt+knowledge.PromptSection(facts)+recoveryPromptSuffix+replyGuidance(time.Now(), b.SelfServe, verticalFor(b)), prior, body)
	if err != nil {
		p.log.Error("plain-text recovery failed, using fallback", "error", err, "bot", b.Name)
		return nil, tokens
	}
	msgs = dropRawImages(msgs, p.log)
	msgs = b.expandTemplates(msgs, p.log)
	msgs = expandProducts(msgs, nil, p.log)
	return dropNotify(msgs), tokens
}

// PublicReply handles one message from the public link/widget for the given web
// session. It persists the turn on the "web" channel (so it shows in the inbox),
// runs the reply engine, records usage, and returns the typed replies + tokens
// used. It never sends to WhatsApp. The caller enforces the public guardrails
// (enabled flag, rate limit, daily cap) before calling this.
func (p *Processor) PublicReply(ctx context.Context, b *Bot, sessionID, body string) ([]outbound.Message, int) {
	peer := "web:" + sessionID
	p.convos.RecordInbound(b.ID, peer, body, "", "web", "")
	history := p.convos.History(b.ID, peer)
	var prior []llm.Message
	if len(history) > 0 {
		prior = history[:len(history)-1]
	}
	msgs, source, tokens, aiErr := p.generateReply(ctx, b, body, false, prior)
	if tokens > 0 {
		p.convos.AddUsage(b.ID, tokens)
	}
	// Split internal notify signals (flag for staff, NEVER returned to the public
	// visitor) from the customer-visible messages.
	visible := make([]outbound.Message, 0, len(msgs))
	flagged := false
	for _, m := range msgs {
		if m.Type == outbound.TypeNotify {
			p.flagNotify(b, peer, "web", m, body, "")
			flagged = true
			continue
		}
		p.convos.RecordOutbound(b.ID, peer, transcript([]outbound.Message{m}), "", "web")
		visible = append(visible, m)
	}
	if source == sourceFallback && !flagged {
		p.convos.Flag(b.ID, peer, "enquiry", fallbackNote(aiErr, body), "", "")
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
	return testReplyResult(p.generateReply(ctx, b, body, interactive, prior))
}

// TestReplyFor is TestReply but driven by an already-loaded config instead of a
// registry lookup. The authed test chat has already fetched + authorized the bot,
// so this never returns "bot not found" due to a stale registry (e.g. right after
// creation, or during a deploy when the instance serving the message rebuilt its
// registry at a different time than the one that handled the create).
func (p *Processor) TestReplyFor(ctx context.Context, cfg BotConfig, prior []llm.Message, body string, interactive bool) ([]outbound.Message, error) {
	return testReplyResult(p.generateReply(ctx, cfg.toBot(), body, interactive, prior))
}

// testReplyResult turns a provider outage into an error for the owner's Test
// chat (errors.Is llm.ErrProviderUnavailable) instead of the customer holding
// reply, so the owner learns the AI is down rather than that their bot is broken.
func testReplyResult(msgs []outbound.Message, _ string, _ int, err error) ([]outbound.Message, error) {
	if errors.Is(err, llm.ErrProviderUnavailable) {
		return nil, fmt.Errorf("test reply: %w", err)
	}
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

// notAnsweredNote is the staff-facing reason a message got no automatic reply.
func notAnsweredNote(gateErr error) string {
	if errors.Is(gateErr, ErrMessageLimitReached) {
		return "Not answered — this month's WhatsApp messages are used up. Add a message pack to reply."
	}
	return "Not answered — WhatsApp isn't live on this account yet."
}
