---
name: operator-journey
description: Fill in and check the customer / owner / operator journey table for a feature. Use when scoping, building or testing anything that adds a state, flag, entitlement, grant, setting or status.
---

# Operator-journey check

Why it exists: on 2026-12-09 the founder was told to "set the vertical in admin". The backend
endpoint existed; no admin control did. A feature whose operator step has no screen is not done.

## The table (pm-tech-lead writes it at scope; engineers build to it; QA walks it)

| Question | Must be answered with |
|---|---|
| Who uses it? | customer / owner / operator (admin) / the system on a schedule |
| For each new state, flag, entitlement, grant, setting or status: who sets it, who sees it, who undoes it? | a route + file from `docs/kb/product/SURFACES.md`, or a new screen that is in scope |
| How does the operator know it worked, and what do they see when it fails? | the screen and the message |
| How does someone get in and out? (request → grant → expiry → renewal → revoke) | each step with its screen |
| What will we tell the founder to do after deploy? | every step cites a control that QA clicked |

## Rules
1. An answer of "SQL", "the API", "an env var" or "console", for something an operator does more
   than once, means the feature is NOT done. Add the screen to scope.
2. Every cited control is checked in the code before it is written down:
   `grep -rn "<button label or api method>" web/app web/components` and open the file.
   `SURFACES.md` is the index, the file is the proof.
3. `docs/kb/product/SURFACES.md` gets its new or changed rows in the same change.
4. QA's verdict carries the line `Operator journey: walked` or `Operator journey: not walked (<why>)`.
   "Not walked" blocks `done`.
5. Admin screens are checked as an admin AND as a normal user (must be refused).

## How to walk it (QA)
- Local server with `AUTH_DISABLED=dev` and your own test database (`docs/kb/code/RUN.md`), or the
  test account on the live CRM (`docs/kb/STATE.md` names it). Never the reviewer account.
- Walk request → grant → use → expiry or revoke, on the screens, in that order. Note the route,
  width and theme for each step.
- Make one real cross-origin browser call to each new API prefix (CORS preflight; see `team-protocol` §4).
