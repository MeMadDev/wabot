---
name: release-check
description: Pre-push gates and the post-deploy check on the live URLs. Run by the orchestrator before every push to main and again after the deploy finishes. A change is "shipped" only after the post-deploy part passes.
---

# Release check

`main` auto-deploys (backend → Render, `web/` and `site/` → Vercel). Full detail:
`docs/reference/TEST.md`. Commands: `docs/kb/code/RUN.md`.

## A. Before the push
1. Gates, with output pasted on the ticket: `go build ./... && go vet ./... && go test ./...`;
   the DB-gated suite against your own test database; `npm run build` in `web/` and, if touched, `site/`.
2. Duplicate-route scan (the loop in `docs/reference/TEST.md` §0) prints nothing.
3. New or moved API routes: `TestPreflightEveryRoute` passes (`go test -run TestPreflightEveryRoute ./internal/httpapi/`);
   every router still mounts `answerPreflight`.
4. Migrations: number reserved in `docs/kb/STATE.md`; file is additive + idempotent; 0043/0044 untouched.
5. Secrets: `git config core.hooksPath` prints `scripts/hooks`; the staged diff has no key, token or DB URL.
6. Staging: explicit paths only; `git status --short` shows nothing staged that the ticket does not own.
   Commit message has no co-author or AI footer.
7. Truth surfaces: if a price, plan name, limit or product status changed, run the greps in
   `docs/kb/product/TRUTH_SOURCES.md`.
8. Every "Not verified" item on the tickets is resolved or has a follow-up ticket.

## B. After the deploy (this is what makes it "shipped")
1. `curl -s https://wabot-2v0w.onrender.com/healthz` answers (first call may take 30–60 s on a cold start).
2. For each new API prefix, a preflight from the CRM origin must return 204 with CORS headers:
   `curl -s -o /dev/null -w '%{http_code}\n' -X OPTIONS -H 'Origin: https://app.smartseller.in' -H 'Access-Control-Request-Method: GET' -H 'Access-Control-Request-Headers: authorization' https://wabot-2v0w.onrender.com/api/<prefix>/<path>`
3. Open the changed screens on `https://app.smartseller.in` with the test account, in a real
   browser, with the network tab open: no failed or blocked requests. Walk the operator journey once.
4. Changed marketing pages: open them on `https://smartseller.in`.
5. Render boot log: migrations applied; no `panic`, no `REJECTED`.
6. Anything in B that cannot be done is reported `BLOCKED: <reason>` to the founder. Do not say "shipped".

## C. What to tell the founder
Four headings (Did · Evidence · Not verified · Risks and lessons). Every step you ask the founder
to take cites route + file of a control you opened.
