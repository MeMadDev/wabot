# WhatsApp Pillar — Improvement Backlog

> **Living doc.** Founder-driven analysis of everything to improve in the WhatsApp pillar.
> We work through these **one by one, by priority**, each via the dev-flow ticket board
> (`cmd/ticket` + `/admin/dev-flow`) and the sub-agent team. Created 2026-07-22.
>
> Related: [WHATSAPP_UX_PLAN.md](WHATSAPP_UX_PLAN.md) (items 1–3 shipped),
> [CRM_IA.md](CRM_IA.md) (nav restructure). Live-bot safety: the Meta reviewer + real
> connected numbers ride bot `1226521677202641` — never `syncbots` the live bot; use the
> targeted `psql` update procedure.

**Status legend:** ⬜ not started · 🟡 in progress · ✅ done

---

## A. Catalogue & products

- ⬜ **A1 — Catalogue "show more" / pagination.** Browsing the catalogue caps at the first
  10 products (WhatsApp `MaxListRows` in [buildCatalogue](../../internal/bot/products.go#L230))
  with no offset, so repeat "show more" asks re-send the same 10. Add paging — a "See more"
  row / next-batch — so the customer can browse the whole catalogue.
- ⬜ **A2 — Split product description into public vs AI-internal.** Today one
  [`Product.Description`](../../internal/bot/products.go#L26) is both sent in the WhatsApp card
  ([buildProductCard](../../internal/bot/products.go#L326)) **and** fed to the AI
  ([productInstructions](../../internal/bot/products.go#L143)), so AI-knowledge text leaks into
  the customer message. Add a separate **AI-only** field (feeds the prompt, never sent); keep the
  public description for the card.

## B. Orders & delivery lifecycle

- ⬜ **B1 — Shiprocket (+ other courier) webhook/API.** Ingest shipment status updates from
  delivery partners; show the **order source** on each order in the Orders view.
- ⬜ **B2 — Order lifecycle automated messages.** Confirmed → **shipped** → delivered →
  review-ask, as editable automated WhatsApp messages (restore/upgrade what was in marketing
  earlier). "Shipped" depends on B1 tracking.

## C. Revenue integrity

- ⬜ **C1 — Message metering / wallet.** The pricing card promises 10k messages + ₹100/1,000
  overage + ₹1/template broadcast, but nothing counts or charges it. Build the usage ledger +
  wallet + overage. **Parked pending the founder's dedicated pricing discussion.**
- ⬜ **C2 — Lead-capture leak fix.** The bot sometimes answers a clear buying signal without
  creating an enquiry, so the lead is lost. Sharpen when the bot must emit an enquiry.
  *(Was in build as `enquiry-capture`.)*

## D. Bot intelligence / inbound quality

- ⬜ **D1 — Understand inbound media.** Voice notes, photos, and documents get a generic ack
  today. Add voice transcription + image vision so the bot can actually respond to them.
- ⬜ **D2 — Generation quality.** Content sites still produce fabricated `buy_url`s;
  captioned-media captions get dropped on product calls. Tighten both.
- ⬜ **D3 — Update Meera's prompt.** Refresh the live assistant's system prompt. ⚠️ Use the
  targeted `psql` procedure, never `syncbots` on the live bot. Best sequenced **with A1/A2/D2**
  so the prompt is rewritten once with all changes baked in.

## E. Owner CRM experience

- ⬜ **E1 — Friendly customer names on Leads rows** (shows the raw number today).
- ⬜ **E2 — Sidebar hot-lead count badge.**
- ⬜ **E3 — List-level pause badge** (show when a conversation's bot is paused, from the list).
- ⬜ **E4 — Unify top-level Orders with bot Leads** into one inbox (IA cleanup).
- ⬜ **E5 — Full-screen = two-pane WhatsApp Web layout.** Today the full-screen button blows up
  a single thread. Make it the real WhatsApp Web experience: contacts list on the left, selected
  chat on the right, both visible at once.
- ⬜ **E6 — Staff can send media from the panel.** Replies are text-only today (+ quick-reply /
  product chips). Add sending images, PDFs/documents, etc. *(Outbound images already exist in the
  engine; PDF/document sending was deferred earlier, so this includes building document outbound.)*
- ⬜ **E7 — "Message →" button opens the in-app conversation panel, not external WhatsApp.** On
  the customer profile, Message currently sends you out to WhatsApp web/app. Route it to our own
  conversation panel focused on that contact via the existing `?wa=<contact>` deep link.
- ⬜ **E8 — Rethink the customer Activity timeline (heavy query + duplication).** It fetches
  **all** of a customer's messages (heavy) and duplicates the conversation panel. Trim to a
  lightweight recent-activity / key-events view (orders, enquiries, first contact) and send the
  owner to the full thread via the conversation panel (E7).

## F. Campaign loop follow-ups

- ⬜ **F1 — `campaigns.sent_at` field** (created_at is shown as the send date today).
- ⬜ **F2 — Resume counter double-count fix** (broadcast resume-after-restart miscounts).
- ⬜ **F3 — Shared Dropdown / CampaignDetailModal extraction** (5 diverged dropdown copies).

## G. Hardening / abuse / tech-debt

- ⬜ **G1 — `generateBot` rate limit** (per-workspace/day cap against abuse).
- ⬜ **G2 — botgen preview-job TTL reaper** (preview_ready jobs never expire).
- ⬜ **G3 — FK-race NULL-stamp retry** in `RecordInbound` (campaign attribution).
- ⬜ **G4 — `bots.workspace_id` schema drift** (migration 0001 nullable vs prod NOT NULL).
- ⬜ **G5 — processor.go refactor** (541 lines — split for maintainability).

## H. Error handling & messaging (CRM-wide)

- ⬜ **H1 — Human-readable errors everywhere.** Never show raw API / JSON / status-code errors to
  users (e.g. `(#133010) Account not registered … OAuthException … fbtrace_id`). Two parts:
  1. **Audit** — find every spot across the CRM (frontend toasts/alerts + backend error strings
     passed through) where a raw error leaks.
  2. **Friendly error mapping** — a shared layer mapping known errors (Meta codes like 133010,
     auth failures, network/timeouts, validation) to clear, actionable text, with a safe generic
     fallback for anything unmapped. Never expose `fbtrace_id` / stack / JSON.

---

**Total: 25 items across 8 themes.** Next step: pick the first item by priority and run it
through the dev-flow board (scope → build → review).
