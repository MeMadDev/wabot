# wabot console (web)

Next.js 16 (App Router, Tailwind v4) configuration console for the WhatsApp AI bot
platform. It talks to the Go management API (`/api/*`) described in the root
[README.md](../README.md) and [RUNBOOK.md](../RUNBOOK.md).

## Run

```bash
npm install
npm run dev        # http://localhost:3000
```

Set the backend URL in `.env.local`:
```
NEXT_PUBLIC_API_BASE=http://localhost:8080
```
(For a deployed backend, point this at `https://api.<domain>` and set
`ADMIN_CORS_ORIGIN` on the Go server to this console's origin.)

## Pages

- `/` — **dashboard**: list bots, edit, delete.
- `/setup` — **setup wizard**: number → prompt → templates → review → create.
- `/bots/[id]` — **editor**: name, phone number ID, prompt, and templates.

## Code map

- `lib/api.ts` — typed client + `BotConfig`/`Template` types mirroring the Go API.
- `components/TemplateEditor.tsx` — edits all four message types (text/image/buttons/list)
  with the same field limits the backend enforces.

## Notes

- This is Next.js **16** — see `AGENTS.md`. `params` is a Promise; client components use
  `useParams()`. Google-font imports are avoided to keep builds offline.
- Build: `npm run build` (Turbopack; no lint step in Next 16 — run linters separately).
