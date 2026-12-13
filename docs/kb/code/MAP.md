# MAP — where code lives and where a new thing goes

verified: 2026-12-10 (package list from `ls internal cmd`; one-liners from each package's doc comment).

## Stack (locked decisions)
| Area | Choice |
|---|---|
| Backend | Go, `chi` router, stdlib HTTP clients (no vendor SDKs), `slog` JSON logs |
| LLM | Gemini by default (`GEMINI_MODEL`), OpenAI swappable, behind `llm.Provider` (`LLM_PROVIDER`). Replies are JSON → validated in code → one self-correct retry. Typed provider errors + a per-provider circuit breaker |
| Outbound | Strictly typed messages (text, image, buttons, list, template, notify, catalogue, product), validated against WhatsApp limits before send (`internal/outbound`) |
| Templates and prices | The AI names a template or product; the server substitutes the exact content. Prices are never generated |
| Storage | Postgres on Supabase when `DATABASE_URL` is set; file mode from `bots/` otherwise. Schema = `migrations/*.sql`, applied on boot |
| Auth | Supabase Auth; the API verifies the JWT via JWKS (ES256) on `/api/*`. Platform admin = `app_metadata.role == "admin"` |
| Frontend | Next.js 16 (App Router, Tailwind v4): `web/` = CRM (light theme by default, dark toggle; pet mode light-only), `site/` = marketing site |
| Payments | Razorpay: platform billing (our plans) and, separately, each store's own keys (`internal/payment`) |
| WhatsApp | Meta Cloud API, Tech Provider, Embedded Signup; one System-User token sends for every business. Numbers are read from the DB, never hard-coded |
| Hosting | Backend → Render (`render.yaml`, `Dockerfile`), CRM and site → Vercel (two projects), storefronts → `*.smartseller.in` via `web/middleware.ts`, DB → Supabase. `main` auto-deploys |

## Backend packages (`internal/`)
| Package | Concern | Usual owner |
|---|---|---|
| `httpapi` | Routes, handlers, CORS, auth middleware, rate limits. Routers: `webhook.go` (root), `admin.go` (`/api`), `platform_admin.go` (`/api/admin`), `petshop.go` (`/api/pet`), `public.go` (`/public`) | backend |
| `bot` | Bot config, Registry (number → bot, hot reload), Processor (inbound → reply), and most Postgres stores (bots, messages, events, products, orders, entitlements, quota, customers spine, pet stores). Large: do not add new concerns here | backend |
| `outbound` | Typed outbound messages, `Validate`, WhatsApp limit constants, JSON schema/parse, repair/clip | backend |
| `whatsapp` | Cloud API send, webhook parse + signature, Embedded Signup, templates | backend |
| `llm` | `Provider` interface, Gemini, OpenAI, retry, errors, health, logging | backend |
| `products` | Our SKUs, price-book types, entitlement states, `Satisfies` (single source for "is it live") | backend |
| `knowledge` | Teach your bot: facts, unanswered questions, industry checklists | backend |
| `assistant` | Meera in the CRM: read-only tools, `kb.md`, `kb_pets.md` | backend |
| `langdetect` | Script-based language detection (13 languages + Marathi), `Copy` tables (EN/Hinglish/HI with fallback), `ForConversation` stickiness; shared by bot, assistant and httpapi | backend |
| `petshop` | Pet vertical domain: counter-bill pricing, receipt parameters, templates | backend |
| `trial` | Free-trial requests and the admin-granted timed trial (in flight) | backend |
| `subjects`, `consent`, `scheduler` | Vertical building blocks: what a record is about (a pet), messaging consent, the outbound message queue and send window | backend + db |
| `marketing` | WhatsApp template broadcasts, contacts, campaigns, automations | backend |
| `intel` | The Brain: snapshot, synthesis, recommendations, cross-sell | backend |
| `website`, `importer`, `imgutil`, `storage`, `scrape` | Website builder (content-only generation), product import, image normalisation, uploads to Supabase Storage, page fetch for bot generation | backend |
| `reputation` | Reviews: QR landing, Google link, AI drafts | backend |
| `instagram` | Instagram webhook, send, OAuth | backend |
| `payment`, `delivery`, `connections` | Razorpay provider; courier (Shiprocket); external store connect (WooCommerce) | backend |
| `customer` | Storefront buyer accounts per store (NOT the customer spine) | backend |
| `config` | Every environment variable read | backend |
| `safego`, `safehttp`, `ids`, `obs`, `store`, `activation`, `devflow` | Panic-safe background work; SSRF-hardened client; id validation; request/AI/outbound logs; file-mode conversation log; onboarding milestones; the ticket board | backend |
| `textcap` | Cut text to a byte budget on a character boundary (`Bytes`, `TrimPartial`); every byte cap on text goes through it, never `s[:n]` (customer-visible labels counted in characters use `outbound.Clip`) | backend |

`cmd/server` (entrypoint) · `cmd/ticket` (ticket board write path) · `cmd/syncbots` (file bot
prompt/templates → one workspace's unbound bot; `-workspace -bots` required; refuses Meera and bound bots) · `cmd/backfillprofiles` (spine backfill).
`migrations/` (schema; `embed.go`) · `bots/<id>/` (seed configs: `bot.yaml`, `prompt.txt`, `templates.yaml`).

## Frontend
| Path | What |
|---|---|
| `web/app/**/page.tsx` | Every CRM, pet, admin and storefront route (registry: `docs/kb/product/SURFACES.md`) |
| `web/components/` | Shared UI: `Chrome.tsx` (shell), `Sidebar.tsx`, `AdminShell.tsx`, `Modal.tsx`, `Guidance.tsx`, `Alert.tsx`; folders `pets/`, `admin/`, `billing/`, `broadcasts/`, `contacts/`, `import/`, `orders/`, `website/`, `onboarding/` |
| `web/lib/` | `api.ts` (all API calls + types), `petApi.ts`, `config.ts`, `products.ts`, `pricing.ts`, `pets.ts`, `nav.ts`, `vertical.ts`, `entitlements.ts`, `help/` (Documentation Center content) |
| `web/middleware.ts` | `<slug>.smartseller.in` → `/storefront/[slug]` |
| `site/app/(main)/`, `site/app/(pets)/` | Landing + legal pages; the pets landing (`site/proxy.ts` routes `pets.smartseller.in`) |
| `site/components/`, `site/lib/` | Sections; `config.ts`, `products.ts` (live prices), `pets.ts` (pets copy) |

## Where does a new X go?
| New thing | Home |
|---|---|
| A new concern with its own data | Its own package under `internal/` with its store; not `internal/bot` |
| An owner API route | Inside the `requireWorkspace` group in `internal/httpapi/admin.go`, or a `…Routes(r)` function mounted there. CORS preflight is router middleware (`answerPreflight`); see `GOTCHAS.md` |
| An admin route | `internal/httpapi/platform_admin.go`, inside the `requirePlatformAdmin` group, **plus its screen** |
| A public route | `internal/httpapi/public.go`, with rate limit, cap and kill switch |
| An env var | `internal/config/config.go`, `.env.example` (placeholder only), `render.yaml`, `docs/reference/RUNBOOK.md` |
| A table or column | A new numbered file in `migrations/` (db-architect; number from `docs/kb/STATE.md`) |
| A CRM screen | `web/app/<route>/page.tsx`, menu entry in `web/lib/nav.ts`, a row in `SURFACES.md` |
| An API call from the CRM | `web/lib/api.ts` (or `web/lib/petApi.ts`) |
| A price, limit or plan string | Nowhere new: `docs/kb/product/TRUTH_SOURCES.md` |
| A help page | `web/lib/help/` |
| A plan or spec | `docs/plans/` while live; `docs/archive/` once shipped |
| A decision record | `docs/kb/decisions/LOG.md` (one line); a long-form ADR in `docs/adr/` |

## Single write paths (do not add a second)
- **Catalogue:** `/api/products` (`/products` screen). Bot generation and imports go through an import-preview job.
- **Price book:** `/admin/pricing` → `PUT /api/admin/pricing/{sku}`.
- **Tickets:** `cmd/ticket` CLI; the HTTP board is read-only.
- **Schema:** `migrations/*.sql` only.
- **Bot config:** the API (then `Registry.Reload()`); `cmd/syncbots` only for an unbound test bot of a named workspace (refuses Meera and bound bots).
- **Entitlements:** payment verify/webhook (`internal/httpapi/billing.go`) or the admin grant.
