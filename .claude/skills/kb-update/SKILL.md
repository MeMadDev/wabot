---
name: kb-update
description: How to add or change a file in docs/kb without breaking the one-home-per-fact rule. Use whenever a screen, route, price, plan, limit, migration number or live binding changes, and after every retro.
---

# Updating the knowledge base (`docs/kb/`)

## Rules
1. One home per fact. Find the owning file in `docs/kb/INDEX.md`; change it there; everywhere
   else links to it. If you find the fact in two places, delete one in the same change.
2. Verify before you write. Every backticked path, route, command and line you cite must exist:
   `ls <path>`, `grep -n "<route>" internal/httpapi/*.go`, run the command. If you cannot check
   it, write "unverified" next to it or leave it out.
3. Shipped vs in progress. Only what is on `main` is "live". Uncommitted or unmerged work is
   listed under "in flight" in `docs/kb/STATE.md`, never described as shipped.
4. Rewrite, do not append: `STATE.md` and the feature briefs. Append-only: `decisions/LOG.md`.
5. Keep the caps (lines): INDEX 60 · STATE 80 · PRODUCT 100 · DOMAIN 120 · MAP 120 · RUN 80 ·
   GOTCHAS 60 · each feature brief 80 · each agent memory 100 · team-protocol 90 · CLAUDE.md 150.
   Over the cap: cut or move detail to `docs/reference/`, do not raise the cap.
6. No secrets, no `.env` values, no customer phone numbers or names.
7. Update the `verified:` date of every file you checked against the code, and the table in INDEX.

## Which file owns what
| Change | File |
|---|---|
| A screen added, removed or moved; a new admin control | `docs/kb/product/SURFACES.md` (same change as the code) |
| Price, plan name, message limit, pack price, product status, brand string | `docs/kb/product/TRUTH_SOURCES.md` + its grep |
| A founder decision or ruling | `docs/kb/decisions/LOG.md` (one line, with "supersedes") |
| Live / in flight / blocked; migration numbers; live bot bindings | `docs/kb/STATE.md` |
| Package added or moved; a new single write path | `docs/kb/code/MAP.md` |
| A command, test database, account or env var name | `docs/kb/code/RUN.md` |
| A trap that bit us | `docs/kb/code/GOTCHAS.md` (dated; removed once a test or hook covers it) |
| How a live feature works | `docs/kb/features/<feature>.md` (copy `_TEMPLATE.md`) |

## Check before handing back
```bash
wc -l docs/kb/INDEX.md docs/kb/STATE.md docs/kb/code/*.md docs/kb/product/*.md docs/kb/features/*.md
# every backticked repo path in the file you changed must exist (prints only the missing ones):
grep -oE '`[A-Za-z0-9_./\[\]-]+\.(md|go|ts|tsx|sql|sh|yml|css)`' <file> | tr -d '`' | sort -u | while read -r p; do [ -e "$p" ] || echo "MISSING $p"; done
```
