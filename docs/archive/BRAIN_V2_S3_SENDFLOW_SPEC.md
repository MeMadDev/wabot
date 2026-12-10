# BRAIN_V2 S3 — "Send flow" UI Spec (Daily Brief → real execution)

**Status**: 🟢 ACTIVE — product-designer spec for BRAIN_V2 S3 frontend (dev-flow `brain-v2`, ticket 7ec34992).
**Author**: product-designer. **Date**: 2026-07-10. Extends `web/components/BriefAction.tsx` (the
`DraftPanel`) + `web/components/DailyBrief.tsx`. Implements [BRAIN_V2_PLAN.md](BRAIN_V2_PLAN.md) §5.2/§5.3
against the already-shipped backend (`internal/httpapi/intel_exec.go`). Read-only spec; the Go contract is
authoritative. **Line numbers are HINTS — verify (files edited by parallel sessions).**

## 0. Intent + the governing principle
The owner approved a suggestion; SmartSeller has already **written the message and chosen the exact
people**. This flow makes that feel *done-for-you* while keeping the owner in control: **nothing reaches a
customer until the owner reviews the message + sees exactly who gets it + taps the final send.** It must
never read like "now go build a campaign." Two hard rules: (1) a real review-before-send moment with the
true opted-in count; (2) **no dead buttons** — every terminal state has a real next step.

## 1. Backend contract (verified in `intel_exec.go`)
`POST /api/recommendations/{id}/send`, body `{message?}` (owner-edited; backend falls back to stored draft,
then a fresh draft for the campaign lane only). Branches on `intel.Lane(capability_id)`:

| Outcome | Response fields the UI keys on |
|---|---|
| **Inbox** | `{lane:"inbox", nav:"conversations"\|"reviews_feedback", message, status:"executed"}` |
| **Campaign — already linked** (idempotent) | `{lane:"campaign", campaign_id, audience_count, opted_in_count, already_linked:true}` |
| **Campaign — draft built** (approved template) | `{lane:"campaign", campaign_id, message, audience_count, matched, opted_in_count, audience_sample[]}` |
| **Campaign — needs template** | `{lane:"campaign", handoff:"template_needed", message, audience_count, matched, opted_in_count, audience_sample[]}` |
| **None** (`restock_alert`) | `{lane:"", status:"executed"}` — Go returns `lane:""` (LaneNone), NOT `"none"`; FE detects none via its client-side `LANE` map or `lane===""` |

The **actual broadcast is a separate existing call**: `POST /api/marketing/campaigns/{campaign_id}/send`
(`api.sendCampaign`) — enforces WhatsApp-entitlement + connected-number + opt-in gates unchanged. So
`/recommendations/{id}/send` **prepares** (tags audience, builds a draft campaign, binds the message);
`sendCampaign` **sends**. Do not conflate them.

Lane is knowable client-side before any call — mirror `Lane()`:
```ts
const LANE: Record<string,"inbox"|"campaign"|"none"> = {
  reply_enquiry:"inbox", address_complaint:"inbox",
  winback_whatsapp:"campaign", abandoned_cart_nudge:"campaign", launch_campaign:"campaign",
  recommend_upsell:"campaign", request_review:"campaign", restock_alert:"none",
};
```

## 2. API surface + types (`web/lib/api.ts`)
```ts
sendRecommendation: (id: string, message?: string) =>
  req<SendResult>(`/api/recommendations/${id}/send`,
    { method:"POST", body: JSON.stringify(message !== undefined ? { message } : {}) }),
```
`SendResult` = discriminated union on `lane` + presence of `handoff`/`campaign_id`. Add
`opted_in_count`, `matched`, `campaign_id`, `handoff`, `nav` optional fields. `draftRecommendation`'s type
unchanged.

## 3. Campaign lane — the prepared-draft panel becomes real
Inside `BriefAction`'s draft panel (hero + row identical). Replaces the S2 fake-send `DraftPanel` (remove
the "connect WhatsApp in Marketing to send" copy). States:
- **(a) idle** — CTA stays **"Prepare"** → existing `draftRecommendation`. Keep Dismiss.
- **(b) building** — `draft.busy`. "Writing your message and choosing who to send it to…"
- **(c) review** — recessed panel: label `Ready to review · {audience_count} customers (sample…)`;
  editable textarea + `{name}` hint; audience line "We'll message the {audience_count} customers this
  applies to." (no opted-in claim here — not in the draft response); primary **"Continue to send →"**
  (`--brand`) with microcopy "You'll see exactly who gets it before anything sends."; secondary Dismiss.
- **(d) preparing** — `sendRecommendation(id, edited)` in flight. "Getting your campaign ready…"
- **(e) ready-to-send** — `{campaign_id, opted_in_count M, audience_count N}` (also `already_linked`):
  headline **"Ready to send."**; **"{M} of {N} customers have opted in to messages."** (+ if M<N: "The
  rest haven't opted in, so SmartSeller won't message them."); message now read-only; primary **"Send
  now"** (`--wa-green`) → `api.sendCampaign(campaign_id)`; secondary "View in Marketing →"
  (`/marketing/campaigns`) + "Not now" (collapse; draft persists).
  - **M==0:** no Send; "None of these customers have opted in yet — there's no one to send to." +
    "Manage contacts →" (`/marketing/contacts`).
  - **Not connected:** replace Send with **"Connect WhatsApp to send →"** (message + audience saved).
    Resolve via `api.getMarketingConnection()` lazily on entering (e), or a `connected` flag if backend adds it.
  - **Not entitled:** `sendCampaign` returns 402 → existing global `smartseller:paywall` → PaywallModal. No new UI.
- **(f) sending** — "Sending to {M} customers…"
- **(g) sent/queued** — "✓ On its way to {M} customers." + "Track delivery in Marketing →" (`--emerald`).
  Don't optimistically remove the rec; it clears on next brief regen (now `executed`). On error, inline red + retry.
- **(e′) template_needed** — headline "One quick step first."; body "We've written your message. WhatsApp
  requires it to be saved as an approved template before it can be sent — a one-time review. After that,
  SmartSeller reuses it instantly."; primary **"Save the message as a template →"** →
  `/marketing/templates?prefill={encodeURIComponent(message)}` (opens the existing BuilderModal prefilled);
  secondary "Not now" (draft+audience stay saved).

## 4. Inbox lane — reads completely differently (per-person, not a broadcast)
No draft panel/textarea/audience/"Send to N". One decisive navigate.
- **(a) idle** — CTA: `reply_enquiry` → **"Go reply →"**; `address_complaint` → **"Make it right →"**. The
  title/rationale already says "3 customers are waiting" — no audience line.
- **(b) opening** — tap → `sendRecommendation(id)` (marks `executed`, returns `{nav, message}`), spinner
  "Opening the conversation…", then `router.push` carrying the drafted text:
  - `nav:"conversations"` → `/bots/{botId}/chats?needs=1&reply={encoded}`
  - `nav:"reviews_feedback"` → `/reviews/feedback?draft={encoded}`
  The drafted text rides as a **starting quick-reply chip**, pre-filled into the reply box (editable),
  never auto-sent.
- **Two host-page additions** (query-param reads on existing routes — freeze-safe like today's `?needs=1`):
  1. `chats/page.tsx`: read `reply` → prefill the reply textarea / first quick-reply chip.
  2. `reviews/feedback/page.tsx`: read `draft` → copyable "Suggested reply" strip above the feedback list.
     If out of scope, degrade: navigate without the draft (feedback + contact still actionable).

## 5. Reuse, don't rebuild (R3)
- template_needed → existing Templates BuilderModal (only new code: on mount, `?prefill=` → `setCreating(true)`
  + seed `body`, optional `?suggest_name=`).
- ready-to-send → existing `api.sendCampaign` + campaigns list/detail for tracking.
- inbox → existing staff-reply path (`Processor.ManualReply`, 24h window) via the chats reply box. Zero new send machinery.

## 6. Mobile (360/768/1280)
Panel inline in the DailyBrief card (inherits S2 placement). All CTAs ≥44px; <640 primary `w-full`,
secondary beneath; `sm+` inline. Read-only message + audience lines wrap, no h-scroll. The two-tap
(Continue → Send now) must not push the primary below the fold at 360px — keep ready-to-send compact.
`getMarketingConnection` lazy (only on entering ready-to-send).

## 7. Contract items to confirm with the S3 backend (frontend-requested)
1. **`opted_in_count` absent from `draftRecommendation`** — review state (c) can't show "M opted in";
   revealed at ready-to-send (e). If wanted up front, backend adds it to the draft response. (Degrades.)
2. **Inbox nav has no bot id** — `nav:"conversations"` needs `/bots/{botId}/chats`. Preferred: backend
   returns bot id / ready path on the inbox `/send` response; else FE resolves via `api.listBots()` → first
   non-disabled bot (`Sidebar.tsx` pattern).
3. **Inbox `/send` may return empty `message`** (only reads stored draft) — FE drafts before `/send` for
   inbox to populate the chip, or backend drafts-on-empty. UI degrades to "navigate, no chip."
4. **`connected: bool` on the campaign `/send` response** — saves the extra `getMarketingConnection` call. Optional.
5. **Message locked after build** — bound literal set at `/send`; editing only in review (c) or in Marketing. Confirm acceptable.

## 8. Freeze + 0-token
No nav/routes/default-theme changes; in-place component work + query-param reads on 3 existing routes
(templates, chats, reviews/feedback) — same freeze-safe pattern as `?needs=1`. Storefronts untouched.
0-token render (persisted brief data + JSON; the only LLM call is the pre-existing `DraftMessage`).

## 9. Deliberately OUT
Editing after the campaign is built; auto-opening CampaignDetail; live per-recipient progress in the brief;
a reply composer inside `/reviews/feedback` (copyable suggested reply only); entitlement pre-checks (rely on
402→PaywallModal); cross-sell (that's S5).

## Files (frontend)
- `web/components/BriefAction.tsx` — replace fake-send DraftPanel with the campaign state machine (c→g/e′) + inbox one-tap CTA.
- `web/components/DailyBrief.tsx` — lane routing, `sendRecommendation`, navigation, post-send success (replace `setSent`).
- `web/lib/api.ts` — `sendRecommendation` + `SendResult` union.
- `web/app/marketing/templates/page.tsx` — read `?prefill` (+ optional `?suggest_name`) → open BuilderModal prefilled.
- `web/app/bots/[id]/chats/page.tsx` — read `?reply` → prefill reply box / first chip.
- `web/app/reviews/feedback/page.tsx` — read `?draft` → copyable "Suggested reply" strip (or degrade).

**Backend reference (shipped, do not edit):** `internal/httpapi/intel_exec.go`, `internal/intel/capabilities.go` (`Lane()`).
No new color tokens — reuse `--brand`/`--wa-green`/`--emerald`/`--warn`.
