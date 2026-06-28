# WhatsApp Embedded Signup — Meta Console Setup Runbook

**Audience:** the founder (you), doing the Meta console + approval work. **None of this is code.**
**Goal:** turn the manual "paste Phone Number ID + token" step into a one-click **"Connect WhatsApp"**
popup — Meta handles the seller's business + number + OTP + PIN, and our backend receives the
`waba_id`/`phone_number_id`/token automatically. Same flow WATI / Interakt / AiSensy use.

**Companion docs:** [INTEGRATIONS_PLAN.md](INTEGRATIONS_PLAN.md) (the full engineering plan; this runbook is its §13.A expanded) ·
[CLAUDE.md](../../CLAUDE.md) (project reference).

**Starting point assumed:** you already have a **Meta Business Portfolio** (Business Manager). ✅

---

## 0. The one decision that confuses everyone: "Tech Provider" vs "BSP"

There are two unrelated things both loosely called "Tech Provider":

| | What it is | Do we need it? |
|---|---|---|
| **Tech Provider** (app *type/role*) | A setting on your Meta app saying "this app onboards **other** businesses' WhatsApp accounts." Free, just configuration. **Required** for Embedded Signup to work for customers. | ✅ **YES** |
| **BSP / Solution Partner Program** | The heavy partner program: messaging wallet, credit line, markup billing, revenue commitments. | ❌ **NO — skip it** |

**Why Tech Provider is the right (and lighter) path:** in this model **Meta bills the customer directly**
for their WhatsApp messaging. We hold no wallet, no credit line, no markup risk. We charge only for the
SmartSeller subscription. (Decision D-I1 in INTEGRATIONS_PLAN.md.)

> You do **not** apply to a program. You configure your app as a Tech Provider by setting up WhatsApp
> Embedded Signup and passing App Review for the WhatsApp permissions. That's it.

---

## 1. The critical path (why order matters)

**The code is the easy part. Meta's reviews are the timeline.** They take weeks, you don't control them,
and a rejected app waits **30 days** to retry. So do the slow, externally-reviewed items **first and in
parallel**:

```
STEP 1  Business Verification ............ START TODAY (slowest; days–weeks; rejection = 30-day wait)
STEP 2  Create the app + add WhatsApp .... can do while Step 1 pends (works in dev mode)
STEP 3  Embedded Signup config_id ........ after the app exists
STEP 4  Webhook + redirect URIs .......... dev gives you the exact URLs
STEP 5  App Review (WhatsApp perms) ...... after Step 1 verifies (~2–5 biz days)
STEP 6  Switch app to Live mode .......... after review approves → real customers can self-onboard
```

While Steps 1/5 are in review you are **not blocked from earning revenue** — see §7 (concierge).

---

## 2. STEP 1 — Business Verification (do this first, today)

1. Go to **business.facebook.com** → **Settings (gear)** → **Business Settings**.
2. Left nav → **Security Centre** → **Business Verification** → **Start Verification**.
3. Submit details that **exactly match a government registry**:
   - Legal business name, address, phone, website (`smartseller.in`).
   - A verification document: **GST certificate**, company registration (MCA/incorporation), or a
     utility/bank document in the business name.
4. Verify the business phone/email when prompted.
5. Enable **two-factor authentication** on the business account (required before review).

⚠️ **Accuracy beats speed.** A mismatch (e.g. address differs from the GST cert) → rejection → **30-day
wait**. Double-check every field against your official documents before submitting.

**Time:** usually a few days; can be 1–2 weeks. This is the long pole — that's why it's first.

---

## 3. STEP 2 — Create the Meta app + add WhatsApp

1. Go to **developers.facebook.com** → log in with the **same** Meta account that owns the business.
2. **My Apps → Create App.**
3. App type: choose **Business**. (NOT Consumer, NOT Gaming.)
4. App name: `SmartSeller`. Link it to your **business portfolio** when asked.
5. In the app's left nav → **Add Product** → add **WhatsApp**. (Add **Instagram** later, for Phase 3 —
   skip for now.)
6. App **Settings → Basic**:
   - Note the **App ID** and **App Secret** (you'll hand these to the dev — see §6).
   - Set **Privacy Policy URL** = `https://smartseller.in/privacy` (must be a **live** page — App Review
     checks it; publish the page if it doesn't exist yet).
   - Set **Terms of Service URL**, app icon, **Category = Business / Messaging**.

At this stage the app is in **Development mode** — that's fine. You can already test Embedded Signup with
**your own** WhatsApp number before verification/review clear.

---

## 4. STEP 3 — Build the Embedded Signup configuration (`config_id`)

This is the heart of the one-click flow. It is a **Facebook Login for Business** configuration with the
WhatsApp Embedded Signup feature.

1. In the app → add the **Facebook Login for Business** product (if not already present).
2. Go to **Facebook Login for Business → Configurations → Create configuration**.
3. **Login variation / type:** choose the one for **WhatsApp Embedded Signup** (a.k.a. "WhatsApp Business
   onboarding"). This tells Meta the popup should run the business/number/OTP/PIN onboarding.
4. **Assets / permissions** the configuration requests:
   - `whatsapp_business_management`
   - `whatsapp_business_messaging`
   - `business_management`
5. Set **token type = System User** (gives a long-lived / non-expiring token scoped to the customer's
   WABA — so the seller connects **once**, no re-login).
6. Save → **copy the Configuration ID (`config_id`)**. Hand this to the dev (§6).

> If you also see a "Solution Provider"/"Tech Provider" toggle while setting up WhatsApp, choose
> **Tech Provider** (per §0). Do **not** request "Solution Partner / BSP".

---

## 5. STEP 4 — Webhook + OAuth redirect URIs (dev gives you the exact values)

The backend (Render) receives the events and does the code→token exchange. The dev will give you the
**exact** URLs to paste — register them precisely (a trailing-slash mismatch breaks the flow).

1. **WhatsApp → Configuration → Webhooks:**
   - **Callback URL:** the dev's webhook URL (e.g. `https://wabot-2v0w.onrender.com/webhook`).
   - **Verify token:** the value of our `WHATSAPP_VERIFY_TOKEN` (dev provides — must match exactly).
   - **Subscribe** to the WhatsApp fields: `messages` (and `message_template_status_update` later for
     marketing templates).
2. **Facebook Login for Business → Settings:**
   - **Valid OAuth Redirect URIs:** the dev's callback (e.g.
     `https://wabot-2v0w.onrender.com/oauth/meta_whatsapp/callback`).
   - **Allowed domains for the JavaScript SDK:** `https://app.smartseller.in` (where the popup launches).
   - HTTPS only.

> The popup itself launches from our CRM (`app.smartseller.in`) using the FB JS SDK + your `config_id`.
> The token exchange happens server-side on Render using the **App Secret** — that's why the redirect
> URI points at the Go backend, never at Next.js.

---

## 6. STEP 5 — App Review, then go Live

1. **App Review → Permissions and Features:** request **Advanced Access** for:
   - `whatsapp_business_management`
   - `whatsapp_business_messaging`
   - `business_management`
2. For each, Meta wants a **screen recording** showing the capability in your product + at least one live
   API call. Record the Embedded Signup popup connecting a number, and a message being sent/received.
   (The dev can help produce a clean demo against a test workspace.)
3. Provide reviewers a **working CRM demo login** (a test workspace) and the live **Privacy Policy** URL.
4. After approval → **switch the app to Live mode** (toggle at the top of the dashboard).

⚠️ **The #1 reported failure:** if Advanced Access isn't granted, the permissions silently don't appear
and the popup "breaks" for customers. Don't skip the App Review step.

**Time:** ~2–5 business days after Business Verification clears.

---

## 7. While you wait: you are NOT blocked from launching

Approvals take weeks. Revenue doesn't have to. For the first ~10–50 sellers, use **concierge onboarding**
(INTEGRATIONS_PLAN.md §15):

- Everything else is already live & self-serve: signup, AI website + storefront, product catalogue, the
  WhatsApp AI bot, web-chat widget, CRM.
- **You** do the 10-minute WhatsApp setup per seller: add their number to your Business Manager, generate
  the token + Phone Number ID, paste into their bot's **Settings** (encrypted, write-only — works today).
- When Embedded Signup goes Live, a one-time backfill copies those tokens into the new system — **no
  seller is stranded, nothing is redone.** Concierge cost drops to zero.

This is the classic "do things that don't scale" MVP: revenue + case studies now, automation later.

---

## 8. The handoff — secrets the dev needs (never put these in git)

After Steps 2–4, give the dev these values (they go into Render env vars):

| Secret | Where you got it | Used for |
|---|---|---|
| `META_APP_ID` | App → Settings → Basic | identifies the app to the popup + token exchange |
| `META_APP_SECRET` | App → Settings → Basic | server-side code→token exchange (back-channel) |
| `META_CONFIG_ID` | Facebook Login for Business → your configuration | launches the right Embedded Signup popup |
| `WHATSAPP_VERIFY_TOKEN` | you choose it; must match what you paste in the webhook config | webhook handshake |

The per-customer access token is **not** something you paste — Embedded Signup produces it automatically
and the backend stores it encrypted, per workspace.

---

## 9. What to do today — checklist

- [ ] **STEP 1:** Submit Business Verification (the long pole — start now).
- [ ] **STEP 2:** Create the `SmartSeller` Business app, add WhatsApp, set Privacy Policy URL + icon.
- [ ] Publish a **Privacy Policy** page at `smartseller.in/privacy` if it doesn't exist (review needs it).
- [ ] **STEP 3:** Build the Embedded Signup `config_id` (System-User token, Tech Provider).
- [ ] Hand the dev `META_APP_ID`, `META_APP_SECRET`, `META_CONFIG_ID` (§8).
- [ ] **STEP 4:** Paste the dev's webhook + redirect URIs once they're provided.
- [ ] **STEP 5:** Submit App Review (record the demo); switch to Live when approved.
- [ ] **In parallel:** line up 5–20 pilot sellers; onboard the first few via concierge (§7).

---

## 10. Common gotchas

- **App in Development mode** can only message a handful of test recipients — fine for *testing* the popup
  with your own number, but you need **Live + App Review** to onboard real sellers.
- **Redirect URI must match exactly** (scheme, host, path, no stray slash) or the OAuth callback fails.
- **Business Verification mismatch** = rejection = 30-day wait. Match your GST/registration documents
  field-for-field.
- **Number eligibility:** the seller's number must not be currently active on the consumer WhatsApp /
  WhatsApp Business app; migrating an existing API number is supported. Embedded Signup does not hand out
  new phone numbers.
- **Register within 14 days:** after Embedded Signup, the number must be registered (PIN set) within 14
  days or the onboarding expires — our backend does this automatically right after the popup completes.
