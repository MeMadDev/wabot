# BRAIN_V2_S5_SPEC.md — Entitlement-aware Brain suggestions + gentle cross-sell

**Status**: 🟢 SCOPE LOCKED (pm-tech-lead, 2026-07-11). Dev-flow `brain-v2`, ticket `db424efe`.
**Owner**: backend-engineer (snapshot + gate + cross-sell selector + billing lane) → frontend-engineer
(billing-lane render, minimal) → qa-blackbox (gate) → security-auditor (light — no new send surface) →
pm-tech-lead (combined review).
**Subordinate to** [BRAIN_V2_PLAN.md](BRAIN_V2_PLAN.md) §12, MANIFESTO_ALIGNMENT §2.1 (SmartSeller-as-doer,
AI in the background), PRODUCTS_PLAN (P-D2 try-free→pay-to-go-live), TEAM.md R1–R8.
**Builds on (both DONE, verified in code)**: S3 execution lanes (`internal/httpapi/intel_exec.go`,
`internal/bot/intel_exec_store.go`), S4 agent memory (`RecentDismissals`/`suppressDismissed` in
`engine.go`). S5 adds a new **billing lane** alongside S3's inbox/campaign lanes and reuses S4's dismissal
suppression for cross-sell anti-nag.

## 0. The founder bar (keep central)
Advise a business on the pillars it has **unlocked (live)**; only **lightly** cross-sell the ones it
hasn't — "unlocked WhatsApp → grow via WhatsApp; also suggest 'build a website, we can promote you like
this', but NOT extended, just a suggestion, related to that pillar." Light, honest, never a hard upsell.
Two non-negotiable consequences:
1. **Never suggest an un-executable action.** If a capability's pillar isn't live, don't surface it — no
   paywall dead-ends.
2. **Cross-sell is a whisper, not a pitch.** ≤1 per brief, always lowest tier, never above real customer
   work, suppressed the moment it's dismissed, one plain pillar-related line — no feature dump. Enforced
   in **deterministic code**, not entrusted to an LLM.

## 1. Decisions locked (§12.4)

### D1 — Cross-sell = a capability, but **engine-injected deterministically** (blend of §12.4 (a)+(c))
Cross-sell is a **capability** in the data model (registered id, a `billing` lane, rides S4 memory + the
persisted `recommendations` row + the S2 render) — but **injected by the engine deterministically, never
emitted by an LLM agent.** Capability model → reuses the whole pipeline (persisted rec, dismiss/execute,
S4 suppression, a new `Lane()` the frontend routes). Deterministic injection → the "light, not extended"
bar can't be guaranteed if an LLM decides when/how hard to pitch; code hard-enforces ≤1/brief, always
lowest tier, "no cross-sell when there's urgent work", and fixed one-line copy. **0 added LLM tokens.**
Agents never see cross-sell caps (`capabilityCatalog()` excludes them) and may not emit them (`runAgent`
rejects agent-emitted `crosssell_*`). Rejected: pure-(a) LLM-emitted (over-pitch), pure-(c) synthesis
string-injection (loses lane+memory reuse), a "Growth Advisor" agent (a roster seat that only pitches =
the over-selling the founder warned against).

### D2 — "Unlocked" = **LIVE** (`EntitledTo`), the one existing predicate
`EntitledTo` (`internal/bot/entitlements_store.go`) = a `workspace_products` row in **`active` or
`past_due`** for the sku **or** `all_access`. Same predicate the marketing send (`marketing.go:712`),
whatsapp-connect, website-publish, reviews-activate gates already use. S5 reuses it verbatim (R1/R3).

| Pillar state | Predicate | Brain behaviour |
|---|---|---|
| **LIVE** | `EntitledTo`=true (active/past_due/all_access) | Full advice: caps advisable + executable. |
| **TEST / CANCELED** | row exists, state ∈ {test,canceled}; `EntitledTo`=false | Not advisable. Go-live cross-sell target. |
| **ABSENT** | no row | Not advisable. Add cross-sell target. |

**§12.1 flagged WRONG vs code**: real `EntitledTo` does NOT re-check `current_period_end` at query time
(lapse handled by `ProcessLapses` flipping state), counts `past_due` as live (grace), treats `all_access`
as every pillar. Do not re-derive a `current_period_end` check in intel — it would double-gate and could
disagree with the marketing engine.

### D3 — Capability → required-live-SKU gate map
The binding constraint for a **campaign** cap is the send channel = WhatsApp (because `sendCampaign` is
gated on `products.WhatsApp`), regardless of topical pillar.

| Capability | Lane | Required LIVE pillars | Rationale |
|---|---|---|---|
| `reply_enquiry` | inbox | **whatsapp** | reply goes out on the WhatsApp number. |
| `address_complaint` | inbox | **reviews** | complaints sourced from `reputation_responses`; nav = Reviews feedback tab. |
| `winback_whatsapp` | campaign | **whatsapp** | broadcast send. |
| `abandoned_cart_nudge` | campaign | **whatsapp** | broadcast send. |
| `launch_campaign` | campaign | **whatsapp** | broadcast send. |
| `recommend_upsell` | campaign | **whatsapp** | broadcast send. |
| `request_review` | campaign | **whatsapp + reviews** | sent via WhatsApp AND lands on Google via Reviews. |
| `restock_alert` | none | **— (ungated)** | internal heads-up, no send; catalogue powers WhatsApp too. |

Gate (deterministic, 0-token): after `groundFindings`, `gateExecutable(findings, live)` drops any finding
whose required pillars aren't all live. Authoritative send-time gates unchanged (last word).

**§12.2 flags**: `request_review` refined reviews-only → **whatsapp+reviews** (WhatsApp send would
dead-end otherwise); `restock_alert` locked **ungated** (gating on website hides a useful WhatsApp-seller
alert); `address_complaint` locked **reviews** (single `reputation_responses` source; no per-complaint
channel tracking).

### D4 — Cross-sell targets: **website, whatsapp, reviews** only
`crosssell_instagram` + `crosssell_marketing` OUT (§6): Marketing is coming-soon/not-buyable + rides the
whatsapp entitlement; Instagram's internal signal is weak AND its activation is itself gated on Meta
review — pitching an un-activatable pillar violates the honesty bar.

### D5 — Cross-sell mechanics
- **Trigger per pillar** — §3 table; each grounded on the **owning (live) pillar's** real data.
- **≤1 per brief** — deterministic cap; fixed priority **whatsapp > website > reviews**.
- **Always lowest tier** — `urgency=this_week`, after every real rec; synthesis never sees it (injected
  after synthesis).
- **Suppressed when urgent** — any `do_now` in the brief ⇒ cross-sell dropped.
- **Only when there's room** — appended only if `< 8` real recs (the persisted cap). Full brief ⇒ none.
- **Anti-nag (S4 reuse, stricter)** — generic backstop = dismissed ≥2×/14d; cross-sell = **dismissed
  ≥1× in 30 days ⇒ suppressed** (one "no thanks" mutes it a month). One extra `RecentDismissals(wsID,
  now−30d)` read.
- **Paywall interaction (no double-gating)** — cross-sell action targets the OWNER: billing lane
  deep-links `/billing?product=<sku>`. Never resolves audience/phones, never sends, can't 402. A
  live-pillar rec always executes (its pillar is live by the D3 gate). No rec both advises and paywalls.

### D6 — Snapshot entitlements
`intel.Snapshot` gains: `LiveSKUs []string` (`live_skus`, built by looping `EntitledTo` over
`products.Pillars` — reuses the exact predicate) + `Entitlements map[string]string` (`entitlements`, raw
sku→state, for state-aware copy). **Never serialized raw to the LLM** — `scopeSnapshot` derives one terse
`"Live on: WhatsApp, Website"` headline line; `presentForLLM` strips the raw map/list. ~+60–75 tokens/brief.

## 2. Capability registry + lane (`internal/intel/capabilities.go`)
Add `CrossSell bool` to `Capability`; register 3 (`crosssell_website`, `crosssell_whatsapp`,
`crosssell_reviews`) with `CrossSell:true`; `capabilityCatalog()` skips them; add `LaneBilling="billing"`
+ `Lane()` returns it for the 3 ids; `isCrossSell(id)` reads the flag.

## 3. Cross-sell trigger table (new `internal/intel/crosssell.go`)
Target pillar must be **not live**; signal earned on **live-pillar data**; copy **state-aware**. Impact
fixed low (30); urgency always `this_week`.

| Cap (priority) | Target | Earned when (all true) | Copy — one plain line |
|---|---|---|---|
| `crosssell_whatsapp` (1) | whatsapp | not live · (website or reviews live) · demand (`OrdersPaid≥3` OR `NeedsReplyCount>0` OR `Enquiries7d>0`) | absent: "People are finding you — replying instantly on WhatsApp turns more of them into orders." · test/canceled: "Your WhatsApp assistant is ready — go live to reply and take orders instantly." |
| `crosssell_website` (2) | website | not live · whatsapp live · steady orders (`Orders7d≥3`) | absent: "You're taking orders on WhatsApp — a simple website lets customers browse and order any time, even when you're closed." · test/canceled: "Your website is ready in preview — publish it so customers can order any time." |
| `crosssell_reviews` (3) | reviews | not live · any pillar live · happy buyers (`OrdersPaid≥5`) · not already collecting (`ReviewsCount30d==0`) · no open unhappiness (`ComplaintsCount==0`) | absent: "Your customers are happy — collecting Google reviews could bring in more walk-ins." · test/canceled: "You're set up to collect reviews — go live to turn happy customers into Google reviews." |

`selectCrossSell(snap, dismissed30d) *Recommendation`: iterate in priority; return the first whose target
is not in `LiveSKUs`, is `Earned(snap)`, not in `dismissed30d`. ≤1. Engine then applies the "no do_now" +
"<8 recs" gates before appending. Thresholds intentionally conservative (founder "light"); boundary-tested.

## 4. Engine + store + API wiring
- **`engine.go`**: `runAgent` rejects `isCrossSell` findings. `GenerateBrief`: after `groundFindings`, add
  `gateExecutable`. After `synthesize` → inject: `if !hasDoNow(recs) && len(recs)<maxRecs { dz:=RecentDismissals(wsID, now−30d); if cs:=selectCrossSell(snap,dz); cs!=nil { append last } }`.
  Constants `maxRecs=8`, `crossSellDismissalWindow=30d`, `crossSellDismissThreshold=1`.
- **`gate.go` (NEW)**: `capabilityRequiredSKUs` (D3) + `gateExecutable`. intel imports `internal/products`
  for SKU string constants only (leaf; no cycle `products←intel←bot`). Do NOT import `products.Store`
  (entitlement reads stay in the bot store).
- **`agent.go`**: `scopeSnapshot` adds the `"Live on: …"` headline line; `presentForLLM` excludes the raw
  map/list. `buildAgentSystemPrompt` one guardrail sentence (composed once): "Only suggest actions for the
  channels this business is live on. Do NOT pitch or suggest signing up for other SmartSeller products."
- **`intel_snapshot.go`**: `BusinessSnapshot` populates `Entitlements` + `LiveSKUs` (0 tokens).
- **`intel_exec_store.go`**: `OutcomeProof` adds `and capability_id not like 'crosssell_%'` (a billing
  click never inflates `actions_7d`/proof).
- **`intel_exec.go`**: `sendRecommendation` adds `case intel.LaneBilling: sendBillingLane` →
  `{lane:"billing", product, url:"/billing?product="+product, status:"executed"}`. No audience/campaign/PII.
  Existing terminal-status gate makes re-send idempotent (409).

## 5. Token impact (~0 added)
Entitlement reads 0 tokens (SQL); LLM exposure = one `"Live on: …"` line × 5 agents ≈ +60–75 tokens/brief;
cross-sell 0 tokens (templated Go, no draft call); gate + `RecentDismissals(30d)` pure SQL. 0 tokens/view.
Budget stays in the §7.1 ~21.7–24.7k band.

## 6. Out of scope
`crosssell_instagram` (weak signal + Meta-review-gated activation); `crosssell_marketing` (not-buyable,
rides whatsapp); multiple cross-sells/brief; LLM-drafted cross-sell copy; the "auto-build template +
auto-select contacts on approve" half of §12's founder paragraph (**that's S3's campaign lane, already
shipped** — S5 does not re-open it; the cross-sell lane is billing-only); web-channel enquiry replies for
non-WhatsApp workspaces; changing `EntitledTo`/paywall/checkout; new caps beyond the 3 + existing 8.

## 7. Migrations / schema
**None expected.** Cross-sell recs reuse the `recommendations` row; `capability_id` free-text, `urgency`
exists (0019). **VERIFY** `recommendations.capability_id` has no CHECK/enum/FK rejecting `crosssell_*`, and
`SaveBrief` doesn't FK-constrain `agent_slug` to `intel_agents` (cross-sell uses a synthetic slug e.g.
`growth`); if either constrains, a tiny additive migration or use an existing slug.

## 8. Tests (R7)
`gateExecutable` (whatsapp-only → promo/reply pass, request_review/address_complaint drop; whatsapp+reviews
→ request_review passes; nothing live → only restock survives; all_access → all; past_due live;
test/canceled/absent not); `LiveSKUs`/`Entitlements` mirror `EntitledTo`; `selectCrossSell` earned/not
boundaries (website at `Orders7d==3` not 2; reviews suppressed when `ReviewsCount30d>0` or
`ComplaintsCount>0`); priority order; ≤1; state-aware copy; suppression (dismissed once/30d → gone; 31d →
back); injection gates (do_now → none; <8 → appended last this_week; 8 → none); `runAgent` rejects
crosssell finding; catalog excludes; billing lane returns `{product,url}` no PII, re-send 409; `OutcomeProof`
excludes `crosssell_%`. Frontend: build green; `recLane('crosssell_website')==='billing'`; CTA →
`/billing?product=website`; 375px. qa-blackbox §7.4 additions: WhatsApp-only shop never gets
request_review/address_complaint but gets winback/upsell + ≤1 cross-sell; all_access → no cross-sell;
test-only-WhatsApp → go-live nudge; busy shop w/ do_now → no cross-sell; dismissed cross-sell gone 30d.

## 9. Freeze / live-safety
No new send path (billing lane navigates to existing `/billing`, never messages a customer; sendCampaign +
ManualReply unchanged/authoritative) → freeze-safe by construction. No nav/route changes (`/billing`
exists; DailyBrief in-place; only the FE `RecLane` map + one render branch grow). No
webhook/processor/registry/storefront changes. Live bot/Meera untouched (QA uses the black-box test
workspace). Migration-free (or one additive CHECK-relax). Rare lapse race caught by the authoritative
`sendCampaign` 402 → existing paywall.

## 10. Files touched (R2)
Backend: `internal/intel/{types,capabilities,engine,agent}.go`, **`internal/intel/gate.go` (NEW)**,
**`internal/intel/crosssell.go` (NEW)**, `internal/bot/{intel_snapshot,intel_exec_store}.go`,
`internal/httpapi/intel_exec.go`. Frontend: `web/lib/api.ts`, `web/components/{DailyBrief,BriefAction}.tsx`.

## 11. Sequencing
After S3+S4 (done). backend → frontend → qa-blackbox → security-auditor (light) → pm-tech-lead. Independently
shippable: makes today's brief honest (never advises the un-buyable) + one gentle growth whisper.
