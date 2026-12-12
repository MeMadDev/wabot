# qa-blackbox — lessons (memory)

Format: `date · lesson · why (evidence) · status (active | promoted | mechanised)`. Cap 100 lines;
one in, one out. No product facts here: those live in `docs/kb/`. Seeded 2026-12-10.

## Lessons
- 2026-12-09 · Every feature needs its OPERATOR journey built and checked; never tell the founder to use a screen without opening the file that renders it · founder was told to "set the vertical in admin" and no admin control existed (backend only) · active
- 2026-12-10 · A chi `r.Route` subrouter answers OPTIONS itself (405): keep the `answerPreflight` middleware and `TestPreflightEveryRoute` (fix `0036bb0`), and make one real cross-origin browser call per new API prefix; "shipped" needs a check on the live URL after deploy · PRODUCTION BUG: every OPTIONS on `/api/pet/*` returned 405, pet mode never loaded in real browsers although all tests passed · active
- 2026-12 (week of 12-07) · Never stop, kill or remove the shared test DB container `ss-testpg`; create your own fresh database inside it and drop only that · an agent removed the container and broke other agents' runs · active
- 2026-12 (week of 12-07) · Never source `.env` for tests and never point `DATABASE_URL` at Supabase; only the orchestrator uses `.env`, for the ticket CLI · DB tests write and delete rows; `.env` is production · active
- 2026-12 (week of 12-07) · A check that cannot run is reported `BLOCKED: <reason>`, never passed and never skipped silently · a live eval could not run because the local `GEMINI_API_KEY` was the rotated dead key · active
- 2026-12 (week of 12-07) · A price, plan name or pricing sentence lives in one constant per app and is listed in `docs/kb/product/TRUTH_SOURCES.md`; rulings go to `docs/kb/decisions/LOG.md` · pet pricing copy drifted across billing, help, landing and Meera after 3 founder rulings in 4 days · active
- 2026-12 (week of 12-07) · Edit only the files the ticket owns; the orchestrator stages explicit paths; never `git add -A`, `git stash`, `git reset --hard`, `git clean` · parallel agents in one working tree overlapped on files · active
- undated · One handler per path: two handlers on `GET /api/products` built green while `/billing` read the wrong data; boot the server and curl the real endpoint · `docs/reference/TEST.md` · active
- 2026-12-10 · Bash tool shell is zsh: `set -- $var` does not word-split (use `${=var}`); the pet worker only sends inside the shop's send window (default 10:00–20:00 IST, widen via PUT /api/pet/settings/send-window) and the bot router caches phone bindings (restart after a SQL bind) · mode-separation S2b/S3 QA lost time on all three
- 2026-12-11 · Hash the files under test (`shasum`) at the start and at the end: the builder edited both S4 files (and added `web/lib/botMode.ts`) mid-run, so early results were for old code and had to be re-run · S4 admin QA · active
- 2026-12-11 · The CRM theme key is `localStorage["od-theme"]`, not `theme`: the old `qa/ui.mjs` never applied dark, so "dark" checks were light; check `data-theme` on `<html>` in every themed run · S4 admin QA · active
- 2026-12-10 · Drive the real UI with a CDP script that logs every :8091 request (OPTIONS + POST status, ACAO header) and supports click/type/shell/nav steps: it gives the cross-origin proof and lets an admin mode switch happen mid-session (scratchpad `qa/ui.mjs` pattern) · S2b/S3 QA

- 2026-12-11 · Run the CRM for QA from a scratch SNAPSHOT of `web/` (rsync without node_modules/.next + `cp -Rc` APFS clone of node_modules, own port), then `git show HEAD:<f> | diff` to state what you tested: another agent rewrote ~40 admin/web files mid-run, and a shared `next dev` would have mixed both · admin QA · active
- 2026-12-11 · CDP driver hygiene: random debug ports in 9400–9800 collide with other agents' Chrome (connects to THEIR browser); use 23000+; delete each `--user-data-dir` on exit (old profiles took ~400 MB while the disk hit ENOSPC and ss-testpg crashed) · admin QA · active
- 2026-12-11 · Admin "Open →" bot links and stat cards reuse OWNER endpoints (`/bots/{id}`, `/api/stats`), which resolve to the ADMIN's own workspace: always follow admin links/stats with another tenant's data seeded · admin QA (Conversations = 0, bot links 404) · active

- 2026-12-11 · To drive model-dependent paths (order/complaint/hot-lead flags) black-box without a key: `go build -overlay` with a copy of `internal/llm/gemini.go` whose `defaultGeminiBase` points at a local node fake returning scripted `{"messages":[...notify...]}`; no repo edit. A dead key only exercises the fallback path · S2b push QA · active
- 2026-12-11 · Never change the settings under test while a timed check is pending (a `reset:true` and a quiet-off edit spoiled two quiet-hours summary runs); use a separate persona per timed check · S2b push QA · active

- 2026-12-11 · Playwright UI probes: the CRM `<html>` scrolls SMOOTHLY, so `scrollTo(0,big)` + 300 ms reads mid-scroll positions; always `scrollTo({top, behavior:"instant"})`. Keyboard-order checks need ~300 ms between Tabs (the tab bar hides 150 ms after a text field blurs, fast Tabs skip it). Both gave false defects first · S4 bottom-tabs QA · active
- 2026-12-11 · A `sticky` element inside `<main class="overflow-y-auto">` that never scrolls (document scrolls) never sticks; check the scroll-container ancestor before trusting a "sticky bar" class change · S4 bot-settings publish bar · active
- 2026-12-12 · Zero-repo-edit AI evals: `go test -overlay` can ADD a new `zz_*_test.go` into a package (map a non-existent repo path to a scratchpad file), reusing package fakes (fakeCatalogue, fakeKnowledge, fakeConvos, fakeOptOut, fakeQuota); prefix every helper (`ae…`) to avoid collisions; make each live checker prove it can fail on a bad reply · pet AI eval · active
- 2026-12-12 · Fake Meta with zero repo edits: `go build -overlay` mapping `internal/whatsapp/{client,templates,onboarding}.go` to copies with `https://graph.facebook.com` → `http://127.0.0.1:9098` (node fake, scripted error codes + template statuses from a state file); side effect: outbound_logs provider becomes the host, so admin "WhatsApp sends failed" (provider-based) can't be judged under it · pet templates QA · active
- 2026-12-12 · For every "send" sheet, also probe the button/feature the sheet does NOT gate: a QUICK_REPLY template was offered and sent from a chat and the customer's tap then vanished (webhook `type:button` → no inbound row); a never-messaged customer's "Open chat" let the owner fill a template before a `no_conversation` refusal · pet templates QA · active
- 2026-12-12 · Model-output guards are prompt-only unless a code backstop exists: script the fake LLM to BREAK each rule (wrong ₹ price, dose, padded capability_id " launch_campaign ") and see what reaches the customer/owner; found 3 gaps that way · pet AI eval · active

- 2026-12-12 · Follow a {{n}} placeholder to the PER-RECIPIENT Graph payload, not the preview: `go build -overlay` swapping `https://graph.facebook.com` (whatsapp/client.go, templates.go) + Razorpay/Gemini bases for a local node fake that logs bodies; campaigns sent the header SAMPLE ("Priya") to all and the Review screen showed samples · Products-mode QA · active
- 2026-12-12 · Before calling a dev-overlay "Issue"/"Failed to fetch" a defect, check your fakes are alive (`ps -p $(cat x.pid)`): the fake JWKS died mid-run (disk at ENOSPC) and produced a false UI error · Products-mode QA · active

- 2026-12-12 · An allow-list guard must be measured by DENSITY, not only by replaying real replies: sum-of-two × k≤20 over a 30-item catalogue accepted 87% of random prices (pets); the corpus replay alone looked clean (0 FP). Probe halved/10x/swap prices and count random acceptance · price-guard replay · active

- 2026-12-12 · Allow-list guards: give the persona a REALISTIC owner prompt full of non-price numbers (since 1995, Shop No. 245, 10 am–9 pm) and quote them as a named item's price; owner bare numbers were allowed for every item ("Royal Canin ₹1,995", true ₹1,499) while catalogue swaps were caught · reply-safety round QA · active
- 2026-12-12 · A long e2e run against a shared tree: rsync the Go tree to a scratch snapshot, sed the fake endpoints into the copy, build from it, and diff hashes at the end; restarting the binary does NOT pick up builder edits (my first pass ran pre-edit code). Use fresh phone prefixes instead of DELETEs (psql -c is one transaction; an append-only table's trigger rolled all deletes back) · same · active

- 2026-12-12 · Campaign-blank QA: probe each unsafe value TWICE, with and without a fallback (with one, the server silently swaps it in: no skip, no reason), and compare the Review count with what actually goes out ("Send to 3" when all 3 are skipped). Re-hash the feature files before the verdict: params.go changed mid-run and J4 had to be re-run on a rebuilt snapshot · campaign template blanks QA · active

- 2026-12-12 · A price guard that ties amounts to item names must be probed for FALSE holds with the TRUE price under one natural word of the name ("Salt ₹28", "Puppy ₹420", "Persian ₹1,850") and with "woh wala, 3 de do" follow-ups; round 4 held 29/30 true prices under the last name word and only a density run over every item showed it · reply-safety final QA · active

- 2026-12-12 · Real-backend UI QA (no mocks): set the CRM copy's `NEXT_PUBLIC_SUPABASE_URL=http://127.0.0.1:<jwks port>`, put a minted ES256 token as `access_token` in `localStorage["sb-127-auth-token"]`, and route only that host's `/auth/v1/user` in Playwright; every API call then hits the real Go server with real tenant auth. `ENCRYPTION_KEY` must be 32 bytes (`openssl rand -hex 32`) · campaign variables final QA · active
- 2026-12-12 · "Top N reasons" lists: seed N+1 distinct reasons and compare the listed sum with the total ("9 will be skipped" listed 8); also check the example contact: if the first contact is skipped, the owner sees no real message at all · same · active

- 2026-12-12 · Probe-set hygiene: give every probe a UNIQUE customer message (the fake LLM keys on it; duplicates mixed I1/I2, GL6/B15 call counts) and never reuse an opted-out phone for START (my "stop offers" XX was my own START undoing the row) · round-6 reply-safety QA · active

- 2026-12-12 · DB fixtures must match the mode contract: a hand-inserted marketing_campaigns row needs `vertical` set to the bot's mode (default '' = products), or the mode-scoped campaign check rightly ignores it and looks like a regression · round-7 STOP QA · active

- 2026-12-12 · "Fix then Resume" journeys: fix the contact through the REAL UI (Add contact / CSV import), not the API: both wipe tags (+ Add wipes attributes), so the fixed contact leaves the audience and its stale "skipped" row stays ("Sent to 30 of 30 · 2 skipped"). Force a resumable `partial` by revoking the plan ~2 s into a 30-contact send (300 ms/recipient) · campaign skipped QA · active
- 2026-12-12 · A gate that counts the AUDIENCE must be probed at quota = real sends: Review said "Send to 2", server 402 "needs 4, only 2 left" (skips counted). `zsh`: never name a loop var `path` (clobbers PATH) · same · active

## My usual mistakes (max 5)
- Walking only the owner's path; the operator (admin) path is where the missing admin control hid.
- Testing handlers in-process and calling it done: no real cross-origin browser request.
- Writing "no defects" without listing what I tried.
- Reading the code and calling it QA.

## Things I must check that are not in my checklist yet
- 2026-12-10 · In a vertical (pet) mode, walk the SHARED pages too (Products, Orders, Billing, Settings, Help, bot Overview/Teach/Setup guide, /setup) — the pet-only screens were clean but every shared page leaked the standard CRM (raw `pet_shop` plan name, boutique checklist, "Live · paid", website/Instagram copy) · founder "so many things are messed up" pass
- 2026-12-10 · Follow every CTA to its destination ("Connect WhatsApp" → /setup said "already set up"; billing "Manage →" → /pet_shop 404); collect hrefs per page with a script · same pass
- 2026-12-10 · Local admin screens need an `auth.users` stand-in table in YOUR test DB (Supabase schema absent → /api/admin/users 500); floating Meera + Setup guide buttons must be checked for covering action buttons at both widths · same pass
- 2026-12-10 · Create the `auth.users` stand-in (with your test users) BEFORE the server provisions workspaces: the orphan-workspace cleanup deletes workspaces whose owner is not in `auth.users` · final pre-push QA setup
- 2026-12-10 · Floating-button overlap: judge with the buttons SETTLED (wait ~1s, opacity > 0.6) at page top, middle and bottom, and confirm by a viewport screenshot; they hide near the bottom and fade on scroll, so a mid-scroll scan gives false hits · final pre-push QA
- 2026-12-10 · State-machine flows (trial request → start → end → ask again) need a clock: a once-per-day limit blocked "Ask for more time" on the same day as the first request; backdate the seed row in YOUR DB to walk the real path, and report the same-day case · final pre-push QA
- 2026-12-11 · Every path that switches mode, not only the switch buttons: "Start trial" also switches a workspace to Pets, with no confirm and no live-number warning · S4 admin QA
- 2026-12-11 · A guard fixed for ONE verb/state (admin revoke = state "none" cancels Razorpay first) must be probed with every other state that reaches the same row: PUT state canceled/test/active wiped `razorpay_subscription_id` with no cancel · admin re-test D3 · active
- 2026-12-11 · A new flag layered on an old one (admin_paused over owner `disabled`): start from the OLD state (owner switched off) then run the new action and its undo; admin pause+resume turned an owner-disabled bot back ON · admin re-test · active
- 2026-12-11 · Health counters named for one product ("WhatsApp sends failed") may count every provider: compare the number with `outbound_logs` grouped by provider; one-tap admin buttons hide among confirmed ones ("Setup only" had no confirm) — click EVERY button once with a DB check · admin re-test · active
- 2026-12-10 · `AUTH_DISABLED=dev` skips workspace resolution, so tenant/mode checks are untestable with it: run a local fake JWKS (node, ES256) as `SUPABASE_URL`, mint per-user tokens, set `HTTPS_PROXY` to a dead port so no LLM/Graph call leaves; read the reply prompt (catalogue, rule blocks) from `outbound_logs.request_body` (first ~8 KB) · mode-separation S2a QA
- 2026-12-12 · When a builder is still editing the files under test, record hashes at start AND end and report the run as covering the start tree only; ask the orchestrator to re-run after the builder hands back · round 10 ran on a tree edited mid-run (price_clause/price_scope) · open
