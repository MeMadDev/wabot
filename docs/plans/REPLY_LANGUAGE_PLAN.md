# Reply in the customer's language: plan

Status: **scoped 2026-12-13 by pm-tech-lead** (dev `reply-language`, ticket 63011532). Nothing is built
until the founder answers §7. Program: Phase 1 WhatsApp AI (`docs/kb/STATE.md`).

Founder requirement (2026-12-13): "we have to send message to the user in the same language he or she
sent us message, for the good experience." Every message a customer gets from the bot is in the
language the customer wrote in.

North Star: **customer satisfaction** and **conversion**. A Tamil or Marathi customer who gets an
English holding line or an English catalogue menu is less likely to finish the order.

Token rule: zero extra LLM calls. Language is decided in code (`internal/langdetect`); fixed lines come
from code tables per language. Price safety and STOP behaviour do not change. Only the language of
the acknowledgement copy changes.

---

## 1. What is true today (verified in code)

- AI replies: `langdetect.Detect` (`internal/langdetect/langdetect.go:76-126`) returns English /
  Hinglish / Hindi / Unknown. `languageLine` (`internal/bot/language.go:9-17`) adds a line for
  Hinglish and Hindi only. `replyRules` (`internal/bot/reply_rules.go:63-66`) tells the model to
  mirror "the language AND script of the customer's LATEST message", naming only Hindi, Hinglish and
  English.
- **Any Devanagari is Hindi** (`langdetect.go:79-80`). A Marathi or Nepali message gets the line
  "reply in Hindi in Devanagari" (`language.go:14`). That line pushes the model to Hindi: **wrong
  today for Marathi.**
- **Tamil, Bengali, Gujarati, Telugu, Kannada, Malayalam, Gurmukhi, Odia and Urdu text is
  classified English** (they are letters, no Hinglish marker, `langdetect.go:82-125`). `languageLine`
  then adds nothing, so only the generic mirror sentence in `replyRules` steers the model. It
  probably replies in that script, but this is **not verified** (no live eval for these languages).
  Every fixed line they receive is English.
- **No customer language is stored anywhere.** There is no column (`grep -i language migrations/`
  finds only the review config and template language). The last 12 turns are in `messages`
  (`PostgresStore.History`, `internal/bot/postgres.go:1035`, `historyLimit = 12` in `convo.go:64`).
  Detecting on the last inbound text at send time is enough. **No migration is needed.**

## 2. Inventory of customer-facing fixed strings

"Lang known" means whether the customer's language can be read at that point without a new lookup.

| # | Where (file:line) | Text (start) | Who receives it, channel | Lang known? | Today |
|---|---|---|---|---|---|
| 1 | `internal/bot/knowledge_reply.go:15-30` `honestCheckReplyFor` | "Let me check that with the team…" | customer: WA, IG, web widget, Test chat (bot did not know the answer) | yes, latest body | EN / Hinglish / Hindi |
| 2 | `internal/bot/price_guard_reply.go:199-203` `holdLine` → `honestCheckReplyFor(body)` | same as #1 | customer, all channels (an invented price was held) | yes, latest body | EN / Hinglish / Hindi. **Separate later ticket (T4)** |
| 3 | `internal/bot/processor.go:22`, used `:861`, `:904` `fallbackReply` | "Sorry, I'm having a little trouble right now 🙏…" | customer, all channels (AI failed) | yes, `lang` computed at `:856` | **English only** |
| 4 | `internal/bot/processor.go:47`, used `:682` `mediaAckTemplate` | "Thanks — got your %s 🙏 A team member…" (+ English kind: "voice note", "photo") | customer, WA (media inbound) | **no**: body is a placeholder; needs the last text turn | **English only** |
| 5 | `internal/bot/processor_optout.go:24-33`, `:100` STOP ack | "You're unsubscribed…" (products / pets) | customer, WA | yes, latest body | EN / Hinglish / Hindi |
| 6 | `internal/bot/processor_optout.go:59`, `:141` `optInConfirm` | "You're subscribed again…" | customer, WA (START) | yes, but "START" is Latin, so the conversation decides | **English only** |
| 7 | `internal/bot/processor_optout.go:63`, `:135` `optInLegacyBlocked` | "You're still unsubscribed… ask the shop" | customer, WA | as #6 | **English only** |
| 8 | `internal/bot/products.go:286` `aiNotesScrubFallback` | "Sorry, I can't share that…" | customer, all channels | yes (reply path) | **English only** |
| 9 | `internal/bot/products.go:368` product card | "Order: <link>" label | customer, all channels | yes (reply path) | **English only**. Name and price are data and stay as they are |
| 10 | `internal/bot/catalogue.go:26-29`, `:150`, `:171`, `:181`, `:186`, `:228-230` | "More", "See more items", "Here's what we offer — tap one to see it:", "More from our range — tap one:", "Our range", "+%d more", "%s — tap one to see it:", "View catalogue", "What are you looking for? Tap a category:", "Browse categories", "Categories" | customer: WA list message (web/Test chat render it) | reply path yes; the "See more" tap (`processor.go:700-716`) has the tapped row title only, so the conversation decides | **English only** |
| 11 | `internal/petshop/petshop.go:127-137` `ConsentAsk` + buttons "Yes, remind me" / "No thanks" | "Would you like %s to remind you…" | pet customer, WA; sent by staff from the CRM (`SendConsentAsk`, `pet_consent_tap.go:125`, handler `httpapi/petshop_customers.go:249`) | **no**: conversation (History) | **English only** |
| 12 | `internal/petshop/petshop.go:128-129` `ConsentReply` (via `pet_consent_tap.go:55`) | "Done! We'll remind you…" / "Okay, no reminders…" | pet customer, WA (button tap) | conversation | **English only** |
| 13 | `internal/httpapi/public.go:23`, `:143` `publicCapReply` | "Sorry, this assistant is taking a break…" | web widget visitor | yes, `body.Text` | **English only** |
| 14 | `internal/httpapi/orders.go:701-707` `orderPaidMessage` (sent `:405` via `notifyCustomer` → `ManualReply`) | "✅ Hi %s, we've received your %s and payment of %s…" | customer, WA, after a payment | **no**: History by phone | **English only** |
| 15 | `internal/marketing/lifecycle.go:75-91` `DefaultAutomationBody` (used `httpapi/order_lifecycle.go:109-113` in the 24 h window when the owner never saved the stage) | "Hi {customer_name}, your order is confirmed ✅" etc. (5 events) | customer, WA | **no**: History by phone | **English only** |
| 16 | `httpapi/order_lifecycle.go:109` owner `FreeformBody` | the owner's own words | customer, WA | n/a | the owner's language. Owner copy: not translated (§7 Q2) |
| 17 | `httpapi/order_lifecycle.go:120-124` + `sendOrderTemplate` `:224-265` | the owner's approved template | customer, WA, outside the window | n/a | fixed language per template (§5) |
| 18 | `internal/petshop/templates.go:84-126` pet pack (receipt live; refill / grooming / care not yet submittable `:30-32`) | EN + Hinglish variants | pet customer, WA template | receipt: staff pick EN/Hinglish on `/pet/bill` (`web/components/pets/bill/CounterBill.tsx:51`, `LanguageZone`) → `httpapi/petshop_bills.go:121` → `petshop.ReceiptKey` `templates.go:188` | EN / Hinglish (§5) |
| 19 | `internal/bot/bot.go:70-72` owner keyword templates (`MatchTemplate`, `processor.go:835-843`, before any language check) | the owner's own words | customer, all channels | n/a | owner copy. Out of scope; noted in §8 |
| 20 | `httpapi/instagram_webhook.go:168` comment private reply `f.Response` | the owner's funnel text | IG commenter | n/a | owner copy (Instagram is "Coming soon") |
| 21 | Campaigns (`marketing/campaigns.go:84` `Language`) | the owner's chosen template | WA contacts | n/a | §5 |
| — | Silences: `b.Silenced()` `processor.go:472`; plan gate `:524-531`; pause gate `:728-757` | **nothing is sent** (flag for the owner only) | — | — | no copy to translate. **No away / closed-hours line exists** (grep finds none) |
| — | Meera | The sales bot `smartseller-assistant` is an ordinary bot on this same path, so rows 1-10 cover it; its 12 chips are DB templates (row 19). The in-CRM Meera (`internal/assistant`) answers **owners**, not customers: out of scope. `DetectLanguage` (`assistant.go:422-430`) falls back to English for the new values, the same as today | | | |

Not customer-facing (left as they are): staff notes (`fallbackNote`, `notAnsweredNote`, `flagNotify` notes),
`internal/notify/text.go` owner push, receipt skip reasons.

## 3. Detection: the smallest fix (code, 0 tokens)

1. **Script by Unicode block, before the Latin rules.** Count letters per script. If the message
   has any letters in an Indian script, the script with the most letters wins (today "any Devanagari
   wins", unchanged in spirit; "Royal Canin விலை?" is Tamil). Go has every table we need:
   `unicode.Tamil, Bengali, Gujarati, Telugu, Kannada, Malayalam, Gurmukhi, Oriya, Arabic,
   Devanagari`. New `Lang` values: `Marathi, Bengali, Gujarati, Punjabi, Tamil, Telugu, Kannada,
   Malayalam, Odia, Urdu`. Bengali script also covers Assamese, and Arabic script is taken as Urdu
   (it can also be Kashmiri or Sindhi), so the language line names the script and lets the model
   mirror the language (point 3).
2. **Marathi inside Devanagari:** a small marker set of words that are common in Marathi and do not
   occur in Hindi (आहे, आहेत, नाही, काय, मला, तुम्ही, आणि, पाहिजे, हवे, कसे, किती आहे, करा, द्या,
   मिळेल, आम्ही, तुमचा/तुमची/तुमचे). With **one** marker the message is Marathi, otherwise Hindi.
   **Nepali stays Hindi** for fixed lines (Nepali is rare among Phase 1 businesses). Its AI language
   line says "Devanagari — reply in the customer's language (usually Hindi)", so the model can still
   mirror Nepali. The builder takes the marker list from this plan; product-designer and a native
   speaker check it.
3. **Language line for every value** (`internal/bot/language.go`):
   `LATEST MESSAGE LANGUAGE: Tamil (Tamil script) — reply in Tamil, in Tamil script.` Bengali script:
   "Bengali script (Bengali or Assamese) — reply in the same language, in Bengali script." Urdu:
   "Urdu (Arabic script) — reply in Urdu, in Urdu script." English and Unknown still add nothing.
   The `replyRules` mirror sentence stays as written. The language line is what makes it concrete.
   No prompt-size change beyond one line.
4. **Conversation language for fixed lines** (`langdetect.ForConversation(latest, priorUser)`):
   use the latest message's language, unless it is Unknown ("2", an emoji, a media placeholder) or
   a Latin message of at most 2 words detected as English ("ok", "STOP", "START", "thanks"). In
   those cases use the newest earlier customer turn that had a language. This applies to **fixed
   lines only**. The AI reply path keeps today's latest-message rule, which the live eval
   2026-12-13 passed. §7 Q3 asks the founder.
5. **Later sends** (`Processor.CustomerLanguage(botID, waID)`): run `ForConversation` over
   `History(botID, waID)` user turns. This is one indexed read of at most 12 rows, and only on
   sends that are already rare (order paid, order update, consent ask, media ack). The phone is
   normalized first (`marketing.NormalizePhone`), because History is keyed by wa_id. With no
   history the line is sent in English.
6. **Copy tables:** `langdetect.Copy` (a `map[Lang]string` with `In(lang)` fallback). Each fixed
   line keeps its single home next to its owner (R1). The table only adds languages. Fallback
   chain: Marathi → Hindi → English; Hinglish → English; any language without a reviewed entry →
   English (today's behaviour, never worse).
7. **WhatsApp limits:** labels are checked against `outbound` limits in a test for every language
   (list button / CTA ≤ 20 characters, row and section titles ≤ 24). Limits count characters, so
   Indic text fits (`docs/kb/product/DOMAIN.md:26`).

## 4. Build tickets (sequenced, owned files do not overlap)

| Ticket | Owner | Files owned | Depends on | Must not touch |
|---|---|---|---|---|
| **T1** detection + language line + Copy type + CustomerLanguage | backend-engineer | `internal/langdetect/**`, `internal/bot/language.go`, `internal/bot/language_test.go` (new) | — | `internal/bot/price_*`, `internal/assistant/**`, `reply_rules.go` |
| **T2a** reply-path fixed lines (rows 1, 3-12) | backend-engineer | `internal/bot/knowledge_reply.go`, `processor.go`, `processor_optout.go`, `products.go`, `catalogue.go`, `pet_consent_tap.go`, `internal/petshop/petshop.go`, and their `_test.go` files (`processor_test.go`, `processor_optout_tap_test.go`, `catalogue_test.go` if present, `petshop_test.go`), new `internal/bot/reply_copy_test.go` | T1 | `internal/bot/price_*` (other agents are editing them), `internal/httpapi/**` |
| **T2b** later sends (rows 13-15) | backend-engineer (second builder, parallel with T2a) | `internal/httpapi/public.go`, `internal/httpapi/orders.go`, `internal/httpapi/order_lifecycle.go`, `internal/marketing/lifecycle.go`, their `_test.go` files | T1 | `internal/bot/**`, `internal/petshop/**` |
| **T3** KB + help copy | orchestrator via `kb-update` (docs only) | `docs/kb/product/DOMAIN.md` (language line), `docs/kb/features/*` touched by the reply path, `docs/kb/STATE.md`, `web/lib/help/` page on bot language if one exists (check first) | T2a, T2b | code |
| **T4 (later)** price hold line in the conversation language | backend-engineer | `internal/bot/price_guard_reply.go` (+ test): `holdLine` takes the conversation `lang` from `finishReply` / `enforcePrices` instead of re-detecting `body` | after the current price-guard work is committed | everything else |

Notes for builders:
- **T2a** keeps `honestCheckReplyFor(body string)` with the **same signature** and adds
  `honestCheckReplyIn(lang)`. The price hold line (row 2) then picks up the new scripts through the
  existing call without any edit to `price_*`. Conversation stickiness for it waits for T4.
- **T2a** threads `lang` into `expandProducts` / `buildCataloguePage` / `buildCategories` (all
  callers are in `processor.go`). `catalogueMoreGate` uses `CustomerLanguage`.
  `SendConsentAsk` computes the language itself (it is a Processor method), so
  `httpapi/petshop_customers.go` is untouched. Media ack: the kind word ("voice note") comes from
  a small per-language table, or the non-English line leaves the kind out.
- **T2a** adds `lang` to the `replied` and `inbound media acknowledged` log lines (operator
  visibility, 0 cost).
- **T2b** `DefaultAutomationBodyIn(event, noun, lang)`; the owner's saved `FreeformBody` is sent
  unchanged (§7 Q2). `orderPaidMessage(o, lang)`. `publicCapReply` is chosen by
  `Detect(body.Text)`.
- **Translations:** EN / Hinglish / Hindi entries ship in T2a and T2b. Hindi and Hinglish copy is
  checked by product-designer, and by a native speaker per decisions LOG D12 practice. Regional
  entries (Marathi, Tamil, …) ship **only** for the languages the founder picks (§7 Q1), each
  checked by a native speaker. Unreviewed copy is never shipped. Until then those languages get
  English fixed lines, the same as today, **but AI replies in their language from T1**.
- **Side finding (not in scope, own ticket):** `notifyCustomer` sends through `ManualReply`, which
  calls `afterManualSend` and **pauses the AI on that thread** (`processor.go:283-288`). So an
  order-paid or order-update message silences the bot for that customer until auto-resume. Check
  whether this is intended.

Reviewers: **code-reviewer** (all). **qa-blackbox** (Test chat walk per language + a WA inbox
check). **security-auditor**: required for T2b only, because `public.go` is a public route.
Copy-only change, no new route; check that no input reaches the copy table key except through
`Detect`. **db-architect skipped**: no schema. **product-designer**: copy tables and catalogue
labels (lengths, tone). **frontend: none**. There is no owner setting, because language follows
the customer.

## 5. WhatsApp templates (Meta-approved): what is realistic

Meta facts (checked 2026-12-13): one template **name** can exist in several languages, each
translation is a separate template that counts toward the limit and is reviewed separately, and the
send names the language code (`"language": {"code": "hi"}`); Meta delivers exactly that language
and does not translate. Supported codes include `en`, `en_IN`, `hi`, `mr`, `bn`, `gu`, `pa`, `ta`,
`te`, `kn`, `ml`, `ur`. **Odia, Assamese and Nepali are not supported.**
([supported languages](https://developers.facebook.com/documentation/business-messaging/whatsapp/templates/supported-languages/),
[templates overview](https://developers.facebook.com/documentation/business-messaging/whatsapp/templates/overview))

Recommendation:
- **This dev: no template change.** Receipts keep the staff's EN/Hinglish choice on `/pet/bill`.
  Campaigns and order templates keep the owner's chosen template.
- **Reminders (REMINDERS_AND_GROWTH_PLAN producer ticket):** pick the variant per contact from
  `CustomerLanguage`: Hindi / Hinglish / Marathi → Hinglish variant, otherwise English; fall back
  to the other approved variant (`ReceiptKey` pattern). Add this as one line to that plan's
  producer ticket, not here.
- **Later (deferred, needs the founder):** (a) a Devanagari Hindi pack variant (`hi`), which means
  new Meta reviews plus a native review (D12); (b) owner templates with several translations under
  one name, with the campaign send picking per contact by `CustomerLanguage` and falling back to the
  template's own language. That needs a template-group model in the CRM: frontend + backend, a real
  feature, not Phase 1.
- **Out of scope:** translating owner templates or owner copy automatically (it would cost an LLM
  call, and the owner stays in control of their own words).

## 6. Acceptance checks

T1
1. `go test ./internal/langdetect/ -run Detect -v`: the table covers "வணக்கம், விலை என்ன?" → Tamil, "দাম কত?" →
   Bengali, "ભાવ શું છે?" → Gujarati, "ధర ఎంత?" → Telugu, "ಬೆಲೆ ಎಷ್ಟು?" →
   Kannada, "വില എത്ര?" → Malayalam, "ਕੀਮਤ ਕੀ ਹੈ?" → Punjabi, "ଦାମ କେତେ?" → Odia, "قیمت کیا ہے؟" → Urdu,
   "मला किंमत सांगा, किती आहे?" → Marathi, "कितना है?" → Hindi, "Royal Canin விலை?" → Tamil. **Every
   existing case unchanged.**
2. `go test ./internal/bot/ -run LanguageLine -v`: each new Lang gives a line naming its language
   and script; English and Unknown give "".
3. `go test ./internal/langdetect/ -run ForConversation -v`: "ok" after Hindi → Hindi; "2" after Tamil →
   Tamil; "STOP" after Hinglish → Hinglish; "price list please" after Hindi → English; no history → the
   latest message's own result.
4. `go build ./... && go vet ./... && go test ./internal/bot/ ./internal/assistant/ ./internal/langdetect/`
   green (Meera's `language_test.go` unchanged).

T2a
5. `reply_copy_test.go`: every fixed line has EN, Hinglish and Hindi entries (plus approved regional
   entries); `Copy.In` falls back as in §3.6; every catalogue and consent label in every language
   passes `outbound.Validate` (send a built list message per language through `ValidateSend`).
6. Fallback: a fake LLM error with a Hindi body → the Hindi fallback; with a Tamil body and no Tamil
   entry → English (unchanged).
7. Media ack: History with a Hindi turn + a photo → Hindi ack; no text history → English.
8. STOP/START: `go test ./internal/bot/ -run 'OptOut|Stop|Start|Decline' -v`. All existing cases pass
   **unchanged** (opt-out decision, writes, revoke). New: START after a Hindi conversation → Hindi
   re-subscribe line.
9. `git diff --stat -- internal/bot/price_*` shows **no lines from this ticket**, and
   `go test ./internal/bot/ -run Price` is green.
10. `go test ./internal/httpapi/ -run WebhookE2E` is green, and the full DB-gated suite passes in
    your own `ss-testpg` database (`docs/kb/code/RUN.md`).

T2b
11. Public cap: a fake `PublicUsageStore` over the cap with a Hindi body → the Hindi cap line;
    English body → English (unchanged).
12. Order paid: History with Hinglish turns → the Hinglish message; no history → English (byte-identical
    to today).
13. Lifecycle: an unsaved stage + a Hindi conversation → the Hindi default body; a **saved owner
    body is sent byte-identical**; out-of-window path unchanged.
14. `TestPreflightEveryRoute` green (no route change).

Review (live, part of done)
15. **Live eval per language**: on `app.smartseller.in` → `/bots/[id]/test` (`web/app/bots/[id]/test/page.tsx`),
    test account, a Products bot and a Pets bot. Send one price question each in Tamil, Bengali,
    Gujarati, Telugu, Kannada, Malayalam, Punjabi, Odia, Urdu, Marathi, Hindi, Hinglish and English;
    plus an unknown-answer question in Hindi and in Marathi (row 1 holding line); plus a catalogue
    request in Hindi (row 10 labels). Pass = the reply's dominant script matches the message's (QA
    checks with `langdetect`), the Marathi reply contains a Marathi marker and not "है", and prices
    are byte-identical to the catalogue. Locally `TestLiveLanguageEval` (new, T1 adds it next to
    `TestLiveHotelEval`) runs the same cases; **no working `GEMINI_API_KEY` = BLOCKED**, never passed.
16. WhatsApp: a Hindi message then a photo to the test account's number → the Hindi media ack seen
    in the inbox `/bots/[id]/chats`. No real customer number is used.

## 7. Founder questions (3)

1. **Which regional languages get translated fixed lines in v1, and who checks them?**
   Recommendation: AI replies in all ten scripts now (T1, free). Fixed-line tables for **Marathi,
   Gujarati, Bengali, Tamil, Telugu** first, each checked by a native speaker you name. The others
   get English fixed lines until checked.
2. **Order updates the owner has edited:** send the owner's words as they wrote them, and send our
   default copy in the customer's language only when the owner never edited that stage?
   Recommendation: **yes** (the owner stays in control of their own words).
3. **A 1-2 word English message in a Hindi conversation** ("ok", "STOP", "thanks"): should our fixed
   lines (e.g. the STOP confirmation) follow the conversation's language rather than the one word?
   Recommendation: **yes**. The opt-out itself is unchanged.

## 8. Deferred, and why

- Romanised regional languages (Tanglish, Banglish, Manglish) are detected as English: they need
  marker sets per language and native data. Later.
- Owner keyword templates (row 19) and owner copy are not translated: they are the owner's words,
  and translating them would cost LLM calls.
- Multi-language templates for campaigns and a Devanagari pet pack (§5): a feature in itself.
- Owner Meera (`internal/assistant`) in regional languages: owner-facing, separate ask.
- A stored `customer_profiles.language`: not needed while History covers in-window sends. Revisit
  when reminders pick variants for customers with no recent text (History older than 12 turns
  still works; no messages at all → English).
