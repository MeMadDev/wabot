# pets.smartseller.in — landing design + copy spec

Owner: product-designer (spec) · pm-tech-lead (integration) · frontend-engineer (build). Dev-flow: `petshop-v1`, ticket dd4090ba.
Source design: `~/Desktop/pets smart seller` (founder's Vite app). **Keep the visual system** (coral/ink, Bricolage + Plus Jakarta + JetBrains Mono, companions, motion). Only content, status labels, pricing and a few component labels change.

## 0. Integration decisions (pm-tech-lead + orchestrator)
- Ported into `site/` as route group `app/(pets)` with its own root layout + `pets.css`; `site/proxy.ts` rewrites host `pets.smartseller.in` → `/pets`; apex `/pets*` and `/pet-shop` 308 → pets.*.
- CRM stays on app.smartseller.in. CTAs: Log in → `LOGIN_URL`; Start free → `tryHref("whatsapp")`. **Never** put `pet_shop` in a signup link (it would self-activate the dark vertical).
- **Pricing reads the `whatsapp` SKU** from the live price book (`site/lib/products.ts` `fetchLivePrices`) — what a shop buys today is WhatsApp AI; pet tools are early access. No hardcoded fallback, never ₹0. `pet_shop` stays `coming_soon` in the price book (a live status would make it purchasable).
- Voiceover MP3s are dropped in v1 (they narrate tokens/auto-confirm); hide the voice toggle.
- Hero video: founder 2026-12-09 restored the original `vet-clinic-exam` hero (the `pet-shop-grooming` clip stays in the walkthrough scenes). Clinic front-desk footage only in the Clinic tab.
- Early-access form: **removed** (it collected PII into sessionStorage + mailto an unverified inbox). Replace with "Join the pilot" → `PILOT_MAILTO` and Start free / Log in.
- Main site keeps its indigo theme (`orange-*` maps to indigo in `globals.css`); coral is pets-only.

## 1. Status system
`status: 'live' | 'early' | 'later'` replaces `isLive`. StatusPill: live "Live today" #0B7A43 (dot #12B76A) · early "Early access" #9E5B00 · later "Coming later" #5C5866. Retire "Planned"/"Concept Preview".
Contrast: #FF5B2E only decorative; coral text + white-on-coral buttons use #D83E16.
Only WhatsApp replies are `live`. No stats, testimonials, real brands, "AI-powered" pitch. Banned words (grep gate): `token|queue|walk-in|auto-confirm|1-tap|1 tap|autopilot|TailWag|Sent in 12s|0 clashes`.

## 2. Copy by section

### Nav
Links: How it works (#walkthrough) · Features (#features) · Pricing (#pricing) · Pilot (#early-access). Right: "Log in" text link (≥44px) + "Start free" ink pill (hover #D83E16). Mobile sheet: Start free (coral #D83E16, full width) + Log in (outline #E5DEC9).

### Hero
- H1 (keep): **More time for pets. Less chasing details.**
- Sub: "A WhatsApp system for **pet shops** in India. SmartSeller answers your customers 24/7, today. Pet profiles, WhatsApp bills and reminders are coming to early-access shops."
- Status row: `● Live today: WhatsApp replies` · `● Early access: pet-shop tools` · `● Coming later: clinics`
- CTAs: **Start free** → signup · **See how it works** → #walkthrough
- Under CTAs (13px muted): "Free to try · No app for your customers · Already with us? **Log in**"
- Dark pill on photo: tag "WHATSAPP · LIVE" / "Aarav asked for 3 kg dog food at 10:42 PM · Answered"
- Video alt: "Smiling Indian female veterinarian checking a Golden Retriever puppy in a sunlit clinic"

### Walkthrough (`SCENES`)
H2 **"How SmartSeller Pets works."** Sub: "One live today. Four coming to early-access shops." Scene marker: green for live, #D83E16 otherwise.

| # | tag · status | title | caption | benefit | highlights | mock UI |
|---|---|---|---|---|---|---|
| 01 | WhatsApp Desk · live | Every customer answered | SmartSeller replies to pet parents on your WhatsApp number, day and night. Prices come from your own product list. You can step in any time. | No missed chats after closing time | "Replies 24/7 with your exact prices" · "Step into any chat yourself" | Header "WhatsApp · LIVE"; customer "Aarav: Do you have the 3 kg chicken & rice dog food? Price?"; reply "Yes, Chicken & Rice Adult Dog Food 3kg is ₹1,150. Want us to keep one for you?"; under reply "Answered automatically"; footer chip "Your team sees every chat in one inbox"; caption chip "Your Pet Shop · WhatsApp" |
| 02 | Pet Profiles · early | Every pet, remembered | Open a chat and see the customer's pets: breed, age, notes and what they usually buy. | Know every regular at a glance | "Pets saved under each customer" · "Notes and past purchases" | Bruno card (Golden Retriever · 3 yrs, WEIGHT 29.4 kg, NOTES "No allergies"); "LAST ORDER: Chicken & Rice Adult Dog Food · 3 kg"; owner "Aarav Mehta" |
| 03 | Counter Bill · early | The bill, on WhatsApp | Tap the items, type the number, send. Your customer gets a clean receipt on their phone. Their purchase history builds itself. | No paper slips, no lost history | "Receipt sent on WhatsApp" · "Every sale saved to the customer" | Replaces queue board. "NEW BILL"; "Chicken & Rice Adult Dog Food 3kg × 1 · ₹1,150", "Chew Sticks × 2 · ₹180"; "Total ₹1,330"; button "Send bill on WhatsApp" → "Bill sent ✓✓"; chip "Receipt, not a GST invoice" |
| 04 | Refill Nudge · early | A nudge before the bag runs out | You set how long a bag lasts. Around then, your customer gets a friendly reminder. If they reply, the chat comes to you. | Regulars come back on time | "You set it: 3 kg = 30 days" · "Replies land in your inbox" | Tag "REFILL NUDGE · 3 kg = 30 days"; bubble "Hi Aarav, Bruno's Chicken & Rice dog food may be running low soon. Drop by Your Pet Shop or reply here if you need some."; buttons "Remind later" · "Stop reminders"; footer "Reply STOP to stop reminders"; no "1 TAP/DELIVERED" |
| 05 | Care Reminders · early | Grooming and vaccination reminders | Grooming due? Vaccination date you noted? Your customer is reminded a few days before. Only customers who said yes get reminders. | Pet parents never forget a date | "Only after they tap 'Yes, remind me'" · "One tap to stop, any time" | "GROOMING DUE: Bella · 6 weeks since last groom"; "VACCINATION: Bruno · due around 20 Dec (as noted)"; footer "Only for customers who tapped 'Yes, remind me'" tag "THEIR CHOICE" |

Scene media: 01/03 shop clip; 02/05 shop poster still; 04 dog sticker over #FAF7F2. No clinic video in the walkthrough.

### Feature slider (`SLIDE_FEATURES`, section `id="features"`)
H2 **"What it does"**. Modal CTA → #early-access. Allow `clinicExample: null` (hide box).

| id | title | status | petMood | summary | toggle | overview | steps | shopExample | clinicExample | statusDetail |
|---|---|---|---|---|---|---|---|---|---|---|
| whatsapp | WhatsApp Desk | live | Online & wagging | SmartSeller answers pet parents on your WhatsApp, 24/7. | "Try a reply" → "Answered Aarav ✓✓" | Customers ask about food, prices and timings at all hours. SmartSeller replies on your shop's WhatsApp number with your exact prices, and passes orders and questions to your team. | Replies in seconds, day and night, from your own product list. / Never makes up a price. If it doesn't know, it checks with you. / Step into any chat yourself, any time. | Tell Kabir the 3 kg dog food price at 10 PM, without you picking up the phone. | null | Live today. Start free and test it with your own products. |
| profiles | Pets & Owners | early | Bruno or Milo? | Pets saved under each customer, with notes and past buys. | "Bruno · Dog · 29.4 kg" → "Milo · Cat · 4.6 kg" | Your regulars aren't just phone numbers. Each customer has their pets saved, with breed, age and the notes your team needs. | Save more than one pet per customer, e.g. Aarav with Bruno and Milo. / Note what matters: allergies, a nervous dog at the dryer. / See what they bought last time. | Remember Bella needs unscented shampoo. | null | Early access. Being built now. |
| bill | Bill on WhatsApp | early | Receipt sent | Send the counter bill to the customer's WhatsApp. | "Bill #1042 · ₹1,330" → "Bill sent ✓✓" | No billing machine needed. Tap the items, type the number and send. Every bill quietly builds your customer's purchase history. | Pick items, edit price if needed, send. / Customer gets a clean receipt on WhatsApp. / A receipt, not a tax invoice. Keep your GST bill if you need one. | Send Kabir his bill for Chicken & Rice Adult Dog Food 3kg. | null | Early access. Being built now. |
| refill | Food Refill Nudges | early | Kibble check! | A friendly reminder when a bag may be running low. | "3 kg = 30 days" → "Nudge set ✓" | You decide how long each bag lasts. Around then, the customer gets a gentle nudge from your shop. It's a nudge, not an order. If they reply, you handle it like any chat. | Set it once per product: 3 kg = 30 days. / Nudge goes out with 'Remind later' and 'Stop reminders' buttons. / Their reply lands in your WhatsApp inbox. | Nudge Kabir when Simba's 3 kg bag may be running low. | null | Early access. Only for customers who tapped 'Yes, remind me'. |
| care | Grooming & Vaccination | early | Spa day soon | Reminders for grooming due and the care dates you note. | "Bella · groom due" → "Reminder set ✓" | Grooming every few weeks, vaccination on the date you noted: your customer gets reminded a few days before. SmartSeller only repeats the date you saved. It never gives medical advice. | Grooming-due reminder after the weeks you set. / Vaccination or deworming reminder for a date you noted. / Every message says 'check with your vet if unsure'. | Remind Priya that Bella's grooming is due. | null | Early access. Customers choose to get reminders and can stop any time. |
| clinic | For Vet Clinics | later | Coming later | Appointments and vet-approved reports on WhatsApp. | "Report · waiting for vet" → "Vet approved ✓" | Clinic mode is coming later. It will send appointment reminders, and share reports on WhatsApp only after the vet approves them. | Appointment reminder the day before. / Reports stay on hold until the vet approves. / Approved report sent to the pet parent on WhatsApp. | null | Dr. Kavya approves Milo's report before reception shares it. | Coming later. Tell us if you run a clinic. |

Delete "Manual or Auto Rules" and every queue/token card.

### Workspace switcher
H2 **"Built for pet shops. Clinics next."** Sub "Tap through a sample shop day. Clinic mode is coming later." Default tab `shop` (record `simba`); order Pet Shop, Pet Clinic (+ "Later" pill, mono 10px #5C5866 on #EFEAE1). `primaryAction`/`primaryActionDone` + `previewTag` from data. Manual/Auto block → **reminder consent**: label "(Customer's choice)", toggles "On"/"Stopped".

Data (`token` now holds a tag label; `reminderConsent` replaces `confirmationModes`):

```js
export const WORKSPACE_MODES = {
  shop: {
    id: 'shop', label: 'Pet Shop', status: 'early',
    headline: 'Remember every pet and every bag.',
    subcopy: 'Pet profiles, counter bills on WhatsApp, and reminders your customers asked for.',
    photoAlt: 'Groomer finishing a towel dry on a Golden Retriever in an Indian pet shop',
    clinicName: 'Your Pet Shop, Jaipur · Sample', previewTag: 'Sample · Early access',
    records: [
      { id: 'simba', token: 'Bill #1042', petName: 'Simba', species: 'Indie · 2 yrs', owner: 'Kabir Verma', phone: '+91 98109 •••••',
        visitReason: 'Chicken & Rice Adult Dog Food 3kg', time: '1:00 PM', status: 'Bill ready', statusTone: 'gold',
        lastVisit: 'Reminders: Yes (tapped 6 Dec)', whatsappAction: 'Bill #1042 · Total ₹1,330 · Receipt on WhatsApp',
        prescriptionNote: '3 kg = 30 days. Refill nudge set for day 27.', primaryAction: 'Send bill', primaryActionDone: 'Bill sent' },
      { id: 'bella', token: 'Grooming', petName: 'Bella', species: 'Shih Tzu · 4 yrs', owner: 'Priya Nair', phone: '+91 99001 •••••',
        visitReason: 'Bath & trim', time: '11:30 AM', status: 'Booked', statusTone: 'emerald', lastVisit: 'Prefers unscented shampoo',
        whatsappAction: 'Bella is ready for pickup.', prescriptionNote: 'Next "grooming due" reminder in 6 weeks.',
        primaryAction: 'Mark done', primaryActionDone: 'Done' },
      { id: 'oreo', token: 'Vaccination', petName: 'Oreo', species: 'Persian Cat · 3 yrs', owner: 'Ananya Sen', phone: '+91 98302 •••••',
        visitReason: 'Vaccination due around 20 Dec', time: 'Reminder 17 Dec', status: 'Reminder set', statusTone: 'lilac',
        lastVisit: 'Date noted by the shop', whatsappAction: "Oreo's vaccination is due around 20 Dec. Please check with your vet if unsure.",
        prescriptionNote: 'Repeats only the date you noted. No medical advice.', primaryAction: 'Edit date', primaryActionDone: 'Saved' },
    ],
    reminderConsent: {
      on:  { title: 'Reminders on', desc: 'The customer chose this.', previewReply: 'Kabir tapped "Yes, remind me" on 6 Dec.' },
      off: { title: 'Reminders stopped', desc: 'One tap, any time.',
             previewReply: 'Kabir tapped "Stop reminders". Bills still arrive; reminders don\'t. Typing STOP stops everything.' },
    },
  },
  clinic: {
    id: 'clinic', label: 'Pet Clinic', status: 'later',
    headline: 'Calm appointments. Approved reports.',
    subcopy: 'Coming later: appointment reminders and vet-approved reports on WhatsApp.',
    photoAlt: 'Clinic staff checking a tablet beside a pet parent and Labrador',
    clinicName: 'Sample Vet Clinic, Pune · Sample', previewTag: 'Sample · Coming later',
    records: [
      { id: 'bruno', token: 'Appointment', petName: 'Bruno', species: 'Golden Retriever · 3 yrs', owner: 'Aarav Mehta', phone: '+91 98204 •••••',
        visitReason: 'Annual vaccination', time: '10:30 AM', status: 'Booked', statusTone: 'emerald', lastVisit: '29.4 kg · No allergies',
        whatsappAction: "Reminder: Bruno's appointment is tomorrow at 10:30 AM.", prescriptionNote: 'Reminder goes the day before.',
        primaryAction: 'Confirm', primaryActionDone: 'Confirmed' },
      { id: 'milo', token: 'Report', petName: 'Milo', species: 'Ginger Tabby · 2 yrs', owner: 'Sneha Iyer', phone: '+91 98451 •••••',
        visitReason: 'Blood test report', time: '2:00 PM', status: 'Waiting for vet', statusTone: 'gold', lastVisit: '4.6 kg · Sensitive tummy',
        whatsappAction: "Milo's report, approved by Dr. Kavya (PDF)", prescriptionNote: 'Sent only after the vet approves it.',
        primaryAction: 'Vet approves', primaryActionDone: 'Approved' },
      { id: 'coco', token: 'Request', petName: 'Coco', species: 'Beagle · 5 yrs', owner: 'Rohan Kapoor', phone: '+91 97112 •••••',
        visitReason: 'Paw dressing follow-up', time: '5:15 PM', status: 'Requested', statusTone: 'lilac', lastVisit: '12.1 kg',
        whatsappAction: 'Your 5:15 PM visit for Coco is confirmed.', prescriptionNote: 'Asked on WhatsApp. Staff confirms the time.',
        primaryAction: 'Confirm', primaryActionDone: 'Confirmed' },
    ],
    reminderConsent: {
      on:  { title: 'Reminders on', desc: 'The pet parent chose this.', previewReply: 'Aarav tapped "Yes, remind me".' },
      off: { title: 'Reminders stopped', desc: 'One tap, any time.', previewReply: 'Aarav tapped "Stop reminders".' },
    },
  },
};

export const HOW_IT_WORKS_STEPS = [
  { step: '01', title: 'Start free today', status: 'live',
    description: 'Sign up, add your products and try SmartSeller in test chat. Go live on your WhatsApp number when you pick a plan.' },
  { step: '02', title: 'Add pets, send bills', status: 'early',
    description: "Save each customer's pets and send the counter bill on WhatsApp. Your history builds itself." },
  { step: '03', title: 'Reminders they asked for', status: 'early',
    description: 'Refill, grooming and vaccination reminders go only to customers who tapped "Yes, remind me".' },
];
```
Copy limits: titles ≤28 chars, summaries ≤70, `visitReason` ≤34 (ellipsis at 375), pills ≤16, WhatsApp buttons ≤20.

### Pilot / closing block (section `id="early-access"`, white bg)
- `HOW_IT_WORKS_STEPS` as a 3-up strip (1 col at 375, 3 from 768), mono step number + StatusPill.
- H2 **"Start on WhatsApp today. Get pet tools first."**
- Body: "Sign up free and try SmartSeller with your own products. Want pet profiles, WhatsApp bills and reminders early? Tell us about your shop."
- Buttons on coral card: "Start free" (white bg, ink text) · "Log in" (white/80 outline) · "Join the pilot" → `PILOT_MAILTO` (no form).
- Footer tagline: "WhatsApp system for pet shops in India. Clinics coming later. Part of SmartSeller." Links: Privacy/Terms (smartseller.in), Log in, "by SmartSeller" → smartseller.in.
- Footer fine print (11px): "Names and messages are samples. Pet-shop tools are in early access and may change. SmartSeller sends reminders only on dates the shop sets and gives no medical advice. Each business pays Meta directly for WhatsApp conversation fees."

## 3. Pricing section (`id="pricing"`, bg #FAF7F2, between switcher and pilot block)
Data: `whatsapp` row of the live price book via `site/lib/products.ts` helpers (`termTotal`, `perMonth`, `saving`, `savingPct`, `termLine`). Hide a term whose total is 0. No `DEFAULT_PRICES`.
- Eyebrow (mono, #D83E16) `PRICING` · H2 **"One simple plan. Three ways to pay."** · Sub "Start free and test with your own products. Pay only when you go live on WhatsApp."
- Card: badge (3 Months "Popular" ink pill; Yearly "Best value" #FFD447 pill) → term name (Bricolage 800 20px) + mono line "WHATSAPP · 1 MONTH/3 MONTHS/12 MONTHS" → price (Bricolage 800 44px, 36 at 375) + "/month" → term line (Monthly "Billed every month · auto-renews"; others "₹X paid once for N months", min-h aligned) → savings chip (#E8FAF0 / #0B7A43 "Save ₹2,989 (25%)", empty slot on Monthly) → 4 bullets (check #0B7A43): "Answers customers 24/7 on your WhatsApp number" · "Exact prices from your own list, never made up" · "Orders and questions passed to your team" · "10,000 messages a month included" → CTA "Start free" 48px full width (featured #D83E16; others #FAF7F2 bg, #E5DEC9 border, hover border ink) + "Pay only when you go live" 12px.
- Highlight: Yearly card ink bg, white text, #5EE8A2 checks, coral paw tile top-right tilted 6° (static under reduced motion). Hover -4px + shadow 200ms; focus-visible 2px #D83E16 ring.
- Below: "Every plan includes" panel (white, border #EAE3D7, r24, 2 cols ≥768): Replies in English, Hindi and Hinglish · 10,000 messages a month, then ₹100 per 1,000 · Takes orders and bookings in the chat · Every enquiry saved as a lead · Step into any chat, any time · Pet-shop tools for early-access shops as they launch — pricing confirmed before they do.
- Fine print 12px centred: "Each business pays Meta directly for WhatsApp conversation fees." Then "Already with us? **Log in**".
- Breakpoints: 375 one column (Monthly → 3 Months → Yearly), badges inside card top; 768 three columns, bullets hidden in cards, price 36px; 1280 `max-w-5xl`, gap 24, bullets shown.
- States: loading = real labels + shimmer price slots (`aria-busy`), never ₹0; failure (non-200 / no row / all 0 / >8s) = single card "See pricing in the app" + "Try again" refetch, late success swaps in quietly; partial = remaining cards.

## 4. Meta
- title **SmartSeller Pets: WhatsApp system for pet shops in India**
- description "SmartSeller answers your pet shop's customers on WhatsApp 24/7, today. Pet profiles, WhatsApp bills and refill, grooming and vaccination reminders are in early access."
- og:title "SmartSeller Pets: your pet shop, on WhatsApp" · og:description "Answers customers 24/7 today. WhatsApp bills and reminders customers ask for, in early access. Clinics coming later." · og:locale en_IN · canonical https://pets.smartseller.in/
- og:image 1200×630 ≤200 KB: left 55% grooming poster crop; right ink panel "SmartSeller **Pets**" + "Your pet shop, on WhatsApp." + coral paw tile; 60px safe area.
- JSON-LD Organization + WebSite only (no offers — prices are live).

## 5. Main site — "Solutions by business type" (`site/components/Solutions.tsx`, data `site/lib/solutions.ts`, `id="solutions"`)
Placement: after `<Deliverables />`, before `<MindSection />`, white band (update the band-rhythm comment). Main-site tokens only (indigo `orange-*`, slate, `SectionHeading`/`Container`/`Reveal*`); coral paw allowed as an icon only.
- Eyebrow "Solutions" · H2 "Made for how you run your business." · Sub "One SmartSeller. Set up for your kind of business."
- Cards: (1) **Every business** — Live now (from price-book status) — "Salons, boutiques, home chefs, coaching classes and more. SmartSeller answers your customers on WhatsApp 24/7, with your exact prices." — "Try Free" → `tryHref('whatsapp')`. (2) **Pet shops** — Early access — "Pet profiles, bills on WhatsApp, and food, grooming and vaccination reminders your customers ask for." — "Visit SmartSeller Pets →" → PETS_URL. (3) **Vet clinics** — Coming later — "Appointment reminders and vet-approved reports on WhatsApp." — text link "Tell us you run a clinic →" → support mailto (subject "Clinic early interest").
- Pills: Live now = Deliverables' emerald; Early access = orange-50/orange-700; Coming later = slate-100/slate-600. Clinic card full contrast.
- Responsive: <640 one column, full-width CTAs ≥44px; 640–1023 horizontal cards (icon | text | CTA, CTA wraps below 720); ≥1024 three equal columns `max-w-5xl`. No horizontal scroll.
- Footer: "Pet shops (early access)" → PETS_URL. No new nav item.

## 6. Media
Below-the-fold videos `preload="none"`, poster set, IntersectionObserver play/pause, `muted playsinline loop`; hero poster priority (LCP); reduced motion = poster only. Budgets: above-the-fold media ≤400 KB, full scroll ≤6 MB, `public/pets-media/` ≤7 MB. Verify true 375 width has no horizontal overflow (founder build showed clipping at 375).
Requested from founder (later): 3 short unbranded shop clips (counter handing over a bag; shelf with customer; pet parent reading WhatsApp at home), and a re-recorded voiceover if wanted.
