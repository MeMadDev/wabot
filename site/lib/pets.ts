// Single source for the pets.smartseller.in landing (app/(pets)): copy, sample data
// and media paths. Spec: docs/plans/PETS_LANDING_SPEC.md. Every name and message is a
// sample. Only WhatsApp replies are live; pet-shop tools are early access; clinics
// come later. pet_shop never goes in products= — the pets look rides on the separate
// vertical= hint (petsSignupHref / petsLoginHref), which grants nothing by itself.
import { LOGIN_URL, SUPPORT_MAILTO } from "./config";
import { PLAN_TERMS, termMonthsLabel, tryHref } from "./products";

export type PetStatus = "live" | "early" | "next" | "later";

// "Live today" here vs "Live now" on the main site's Solutions: different surfaces, intentionally.
export const STATUS_LABEL: Record<PetStatus, string> = {
  live: "Live today",
  early: "Early access",
  next: "Coming next",
  later: "Coming later",
};

// ── Auth links (the CRM reads vertical= against its own allow-list) ─────────
const PETS_VERTICAL = "pet_shop";

/** Signup with WhatsApp preselected and the pets look; the vertical is a hint, never a SKU. */
export function petsSignupHref(): string {
  return `${tryHref("whatsapp")}&vertical=${PETS_VERTICAL}`;
}

/** Login in the pets look (look only; writes nothing). */
export function petsLoginHref(): string {
  return `${LOGIN_URL}?vertical=${PETS_VERTICAL}`;
}

// ── Media (public/pets-media, versioned file names, cached immutable) ──────────
const MEDIA = "/pets-media";
export const PET_MEDIA = {
  heroVideo: `${MEDIA}/video/vet-clinic-exam-v1.mp4`,
  heroPoster: `${MEDIA}/img/vet-clinic-exam-poster-v1.webp`,
  shopVideo: `${MEDIA}/video/pet-shop-grooming-v1.mp4`,
  shopPoster: `${MEDIA}/img/pet-shop-grooming-poster-v1.webp`,
  clinicVideo: `${MEDIA}/video/clinic-front-desk-v1.mp4`,
  clinicPoster: `${MEDIA}/img/clinic-front-desk-poster-v1.webp`,
  dogSticker: `${MEDIA}/video/dog-sticker-v2.mp4`,
  catSticker: `${MEDIA}/video/cat-sticker-v2.mp4`,
  catWalk: `${MEDIA}/video/cat-walk-v2.mp4`,
  catSitDown: `${MEDIA}/video/cat-sit-down-v2.mp4`,
  catSitIdle: `${MEDIA}/video/cat-sit-idle-v2.mp4`,
  peekPuppy: `${MEDIA}/img/peek-puppy-v1.webp`,
  peekKitten: `${MEDIA}/img/peek-kitten-v1.webp`,
  sitKitten: `${MEDIA}/img/sit-kitten-v1.webp`,
  happyDog: `${MEDIA}/img/happy-dog-portrait-v1.webp`,
  // Walkthrough narration (macOS "Samantha" female voice, 64 kbps mono), one clip per scene.
  sceneAudio: [1, 2, 3, 4, 5].map((n) => `${MEDIA}/audio/scene${n}-v2.mp3`),
} as const;

// ── Pilot contact + the WhatsApp message card (ExampleChat) ───────────────────
const PILOT_SUBJECT = "Pet shop pilot";
const PILOT_BODY = "Shop name:\nCity:\nWhatsApp number:\nAbout how many regular customers:\n";

export const PILOT_MAILTO = `${SUPPORT_MAILTO}?subject=${encodeURIComponent(PILOT_SUBJECT)}&body=${encodeURIComponent(PILOT_BODY)}`;

export const CHAT_SHOP_NAME = "Your Pet Shop";

/** One incoming WhatsApp message (with its quick-reply buttons) as ExampleChat shows it. */
export type ChatItem = { text: string; footer?: string; time: string; buttons: string[] };

// ── Meta ───────────────────────────────────────────────────────────────────────
export const PETS_META = {
  title: "SmartSeller Pets: WhatsApp system for pet shops in India",
  description:
    "SmartSeller answers your pet shop's customers on WhatsApp 24/7, today. Pet profiles, WhatsApp bills and refill, grooming and vaccination reminders are in early access.",
  ogTitle: "SmartSeller Pets: your pet shop, on WhatsApp",
  ogDescription:
    "Answers customers 24/7 today. WhatsApp bills and reminders customers ask for, in early access. Clinics coming later.",
};

// ── Nav ────────────────────────────────────────────────────────────────────────
export const PETS_NAV = [
  { label: "How it works", href: "#walkthrough", hint: "Five moments on WhatsApp" },
  { label: "Features", href: "#features", hint: "What it does today and next" },
  { label: "Pricing", href: "#pricing", hint: "Free trial, then one price" },
  { label: "Pilot", href: "#early-access", hint: "Get pet tools first" },
] as const;

// ── Hero ───────────────────────────────────────────────────────────────────────
export const PETS_HERO = {
  titleLead: "More time for pets.",
  titleEmphasis: "Less chasing",
  titleTail: "details.",
  subBefore: "A WhatsApp system for ",
  subStrong: "pet shops",
  subAfter:
    " in India. SmartSeller answers your customers 24/7, today. Pet profiles, WhatsApp bills and reminders are coming to early-access shops.",
  statusRow: [
    { status: "live", label: "Live today: WhatsApp replies" },
    { status: "early", label: "Early access: pet-shop tools" },
    { status: "later", label: "Coming later: clinics" },
  ] as { status: PetStatus; label: string }[],
  primaryCta: "Start free",
  secondaryCta: "See how it works",
  underCtaLead: "Free to try · No app for your customers · Already with us?",
  underCtaLogin: "Log in",
  pillTag: "WHATSAPP · LIVE",
  pillText: "Aarav asked for 3 kg dog food at 10:42 PM · Answered",
  videoAlt: "Smiling Indian female veterinarian checking a Golden Retriever puppy in a sunlit clinic",
};

// ── Walkthrough ────────────────────────────────────────────────────────────────
export type SceneId = "desk" | "profiles" | "bill" | "refill" | "care";

export type Scene = {
  id: SceneId;
  number: string;
  /** Seconds the scene runs while the walkthrough plays. */
  duration: number;
  status: PetStatus;
  tag: string;
  title: string;
  /** Shown under the stage AND spoken by the narration clip — word for word, so the
   *  captions stay the source of truth for the audio. Re-record the clip if you edit it. */
  caption: string;
  /** Narration clip for this scene (fits inside `duration`). */
  audio: string;
  benefit: string;
  highlights: [string, string];
};

export const WALKTHROUGH_HEADING = {
  title: "How SmartSeller Pets works.",
  sub: "One live today. Four coming to early-access shops.",
  play: "Play",
  pause: "Pause",
  soundOn: "Sound on",
  soundOff: "Sound off",
};

export const SCENES: Scene[] = [
  {
    id: "desk",
    number: "01",
    duration: 8,
    status: "live",
    tag: "WhatsApp Desk",
    title: "Every customer answered",
    caption:
      "Customers message any time. SmartSeller replies on your WhatsApp with your exact prices. You can step in whenever you like.",
    audio: PET_MEDIA.sceneAudio[0],
    benefit: "No missed chats after closing time",
    highlights: ["Replies 24/7 with your exact prices", "Step into any chat yourself"],
  },
  {
    id: "profiles",
    number: "02",
    duration: 7,
    status: "early",
    tag: "Pet Profiles",
    title: "Every pet, remembered",
    caption:
      "Every customer's pets, in one place. Breed, notes and what they usually buy, right next to the chat.",
    audio: PET_MEDIA.sceneAudio[1],
    benefit: "Know every regular at a glance",
    highlights: ["Pets saved under each customer", "Notes and past purchases"],
  },
  {
    id: "bill",
    number: "03",
    duration: 7,
    status: "early",
    tag: "Counter Bill",
    title: "The bill, on WhatsApp",
    caption:
      "Tap the items, type the number, send. Your customer gets the bill on WhatsApp, and you keep the history.",
    audio: PET_MEDIA.sceneAudio[2],
    benefit: "No paper slips, no lost history",
    highlights: ["Receipt sent on WhatsApp", "Every sale saved to the customer"],
  },
  {
    id: "refill",
    number: "04",
    duration: 7,
    status: "next",
    tag: "Refill Nudge",
    title: "A nudge before the bag runs out",
    caption:
      "Around the time a bag runs out, your customer gets a gentle nudge. If they reply, you take it from there.",
    audio: PET_MEDIA.sceneAudio[3],
    benefit: "Regulars come back on time",
    highlights: ["You set it: 3 kg = 30 days", "Replies land in your inbox"],
  },
  {
    id: "care",
    number: "05",
    duration: 7,
    status: "next",
    tag: "Care Reminders",
    title: "Grooming and vaccination reminders",
    caption:
      "Grooming and vaccination reminders, only for customers who asked. They can stop them with one tap.",
    audio: PET_MEDIA.sceneAudio[4],
    benefit: "Pet parents never forget a date",
    highlights: ["Only after they tap 'Yes, remind me'", "One tap to stop, any time"],
  },
];

/** Mock-UI copy for each walkthrough scene (samples). */
export const SCENE_UI = {
  desk: {
    header: "WhatsApp · LIVE",
    question: "Aarav: Do you have the 3 kg chicken & rice dog food? Price?",
    reply: "Yes, Chicken & Rice Adult Dog Food 3kg is ₹1,150. Want us to keep one for you?",
    replyNote: "Answered automatically",
    footer: "Your team sees every chat in one inbox",
    mediaChip: "Your Pet Shop · WhatsApp",
  },
  profiles: {
    pet: "Bruno",
    breed: "Golden Retriever · 3 yrs",
    weight: "29.4 kg",
    notes: "No allergies",
    lastOrder: "Chicken & Rice Adult Dog Food · 3 kg",
    owner: "Aarav Mehta",
  },
  bill: {
    heading: "NEW BILL",
    lines: [
      { item: "Chicken & Rice Adult Dog Food 3kg × 1", amount: "₹1,150" },
      { item: "Chew Sticks × 2", amount: "₹180" },
    ],
    total: "₹1,330",
    send: "Send bill on WhatsApp",
    sent: "Bill sent ✓✓",
    chip: "Receipt, not a GST invoice",
  },
  refill: {
    tag: "REFILL NUDGE · 3 kg = 30 days",
  },
  care: {
    grooming: { label: "GROOMING DUE", text: "Bella · 6 weeks since last groom" },
    vaccination: { label: "VACCINATION", text: "Bruno · due around 20 Dec (as noted)" },
    footer: "Only for customers who tapped 'Yes, remind me'",
    footerTag: "THEIR CHOICE",
  },
};

/** The refill nudge as the customer sees it (rendered with ExampleChat). */
export const REFILL_NUDGE_CHAT: ChatItem[] = [
  {
    text: "Hi Aarav, Bruno's Chicken & Rice dog food may be running low soon. Drop by Your Pet Shop or reply here if you need some.",
    footer: "Reply STOP to stop reminders",
    time: "10:00",
    buttons: ["Remind later", "Stop reminders"],
  },
];

// ── Feature slider ─────────────────────────────────────────────────────────────
export type FeatureIcon = "message" | "paw" | "receipt" | "bag" | "bell" | "stethoscope";

export type SlideFeature = {
  id: string;
  title: string;
  status: PetStatus;
  petMood: string;
  summary: string;
  defaultState: string;
  toggledState: string;
  icon: FeatureIcon;
  overview: string;
  steps: [string, string, string];
  shopExample: string | null;
  clinicExample: string | null;
  statusDetail: string;
};

export const FEATURES_HEADING = {
  title: "What it does",
  hint: "Swipe or tap any card for details",
  readMore: "Read full details →",
  stepsTitle: "How it helps day to day",
  shopLabel: "Shop: ",
  clinicLabel: "Clinic: ",
};

export const SLIDE_FEATURES: SlideFeature[] = [
  {
    id: "whatsapp",
    title: "WhatsApp Desk",
    status: "live",
    petMood: "Online & wagging",
    summary: "SmartSeller answers pet parents on your WhatsApp, 24/7.",
    defaultState: "Try a reply",
    toggledState: "Answered Aarav ✓✓",
    icon: "message",
    overview:
      "Customers ask about food, prices and timings at all hours. SmartSeller replies on your shop's WhatsApp number with your exact prices, and passes orders and questions to your team.",
    steps: [
      "Replies in seconds, day and night, from your own product list.",
      "Never makes up a price. If it doesn't know, it checks with you.",
      "Step into any chat yourself, any time.",
    ],
    shopExample: "Tell Kabir the 3 kg dog food price at 10 PM, without you picking up the phone.",
    clinicExample: null,
    statusDetail: "Live today. Start free and test it with your own products.",
  },
  {
    id: "profiles",
    title: "Pets & Owners",
    status: "early",
    petMood: "Bruno or Milo?",
    summary: "Pets saved under each customer, with notes and past buys.",
    defaultState: "Bruno · Dog · 29.4 kg",
    toggledState: "Milo · Cat · 4.6 kg",
    icon: "paw",
    overview:
      "Your regulars aren't just phone numbers. Each customer has their pets saved, with breed, age and the notes your team needs.",
    steps: [
      "Save more than one pet per customer, e.g. Aarav with Bruno and Milo.",
      "Note what matters: allergies, a nervous dog at the dryer.",
      "See what they bought last time.",
    ],
    shopExample: "Remember Bella needs unscented shampoo.",
    clinicExample: null,
    statusDetail: "Early access. Ask for a free trial inside the app.",
  },
  {
    id: "bill",
    title: "Bill on WhatsApp",
    status: "early",
    petMood: "Receipt sent",
    summary: "Send the counter bill to the customer's WhatsApp.",
    defaultState: "Bill #1042 · ₹1,330",
    toggledState: "Bill sent ✓✓",
    icon: "receipt",
    overview:
      "No billing machine needed. Tap the items, type the number and send. Every bill quietly builds your customer's purchase history.",
    steps: [
      "Pick items, edit price if needed, send.",
      "Customer gets a clean receipt on WhatsApp.",
      "A receipt, not a tax invoice. Keep your GST bill if you need one.",
    ],
    shopExample: "Send Kabir his bill for Chicken & Rice Adult Dog Food 3kg.",
    clinicExample: null,
    statusDetail: "Early access. Ask for a free trial inside the app.",
  },
  {
    id: "refill",
    title: "Food Refill Nudges",
    status: "next",
    petMood: "Kibble check!",
    summary: "A friendly reminder when a bag may be running low.",
    defaultState: "3 kg = 30 days",
    toggledState: "Nudge set ✓",
    icon: "bag",
    overview:
      "You decide how long each bag lasts. Around then, the customer gets a gentle nudge from your shop. It's a nudge, not an order. If they reply, you handle it like any chat.",
    steps: [
      "Set it once per product: 3 kg = 30 days.",
      "Nudge goes out with 'Remind later' and 'Stop reminders' buttons.",
      "Their reply lands in your WhatsApp inbox.",
    ],
    shopExample: "Nudge Kabir when Simba's 3 kg bag may be running low.",
    clinicExample: null,
    statusDetail: "Coming next. Only for customers who tapped 'Yes, remind me'.",
  },
  {
    id: "care",
    title: "Grooming & Vaccination",
    status: "next",
    petMood: "Spa day soon",
    summary: "Reminders for grooming due and the care dates you note.",
    defaultState: "Bella · groom due",
    toggledState: "Reminder set ✓",
    icon: "bell",
    overview:
      "Grooming every few weeks, vaccination on the date you noted: your customer gets reminded a few days before. SmartSeller only repeats the date you saved. It never gives medical advice.",
    steps: [
      "Grooming-due reminder after the weeks you set.",
      "Vaccination or deworming reminder for a date you noted.",
      "Every message says 'check with your vet if unsure'.",
    ],
    shopExample: "Remind Priya that Bella's grooming is due.",
    clinicExample: null,
    statusDetail: "Coming next. Customers choose to get reminders and can stop any time.",
  },
  {
    id: "clinic",
    title: "For Vet Clinics",
    status: "later",
    petMood: "Coming later",
    summary: "Appointments and vet-approved reports on WhatsApp.",
    defaultState: "Report · waiting for vet",
    toggledState: "Vet approved ✓",
    icon: "stethoscope",
    overview:
      "Clinic mode is coming later. It will send appointment reminders, and share reports on WhatsApp only after the vet approves them.",
    steps: [
      "Appointment reminder the day before.",
      "Reports stay on hold until the vet approves.",
      "Approved report sent to the pet parent on WhatsApp.",
    ],
    shopExample: null,
    clinicExample: "Dr. Kavya approves Milo's report before reception shares it.",
    statusDetail: "Coming later. Tell us if you run a clinic.",
  },
];

// ── Workspace switcher ─────────────────────────────────────────────────────────
export type Tone = "emerald" | "gold" | "lilac";

export type WorkspaceRecord = {
  id: string;
  /** Short label shown on the record card. */
  tag: string;
  petName: string;
  species: string;
  owner: string;
  visitReason: string;
  time: string;
  status: string;
  statusTone: Tone;
  lastVisit: string;
  whatsappAction: string;
  prescriptionNote: string;
  primaryAction: string;
  primaryActionDone: string;
};

type ConsentState = { title: string; desc: string; previewReply: string };

export type WorkspaceMode = {
  id: "shop" | "clinic";
  label: string;
  status: PetStatus;
  headline: string;
  subcopy: string;
  photoAlt: string;
  video: string;
  poster: string;
  clinicName: string;
  previewTag: string;
  noteLabel: string;
  records: WorkspaceRecord[];
  reminderConsent: { on: ConsentState; off: ConsentState };
};

export const WORKSPACE_HEADING = {
  title: "Built for pet shops. Clinics next.",
  sub: "Tap through a sample shop day. Clinic mode is coming later.",
  laterPill: "Later",
  consentLabel: "(Customer's choice)",
  consentOn: "On",
  consentOff: "Stopped",
  previewButton: "Preview WhatsApp",
  messageHeader: "WhatsApp message",
};

export const WORKSPACE_ORDER: WorkspaceMode["id"][] = ["shop", "clinic"];

export const WORKSPACE_MODES: Record<WorkspaceMode["id"], WorkspaceMode> = {
  shop: {
    id: "shop",
    label: "Pet Shop",
    status: "early",
    headline: "Remember every pet and every bag.",
    subcopy: "Pet profiles, counter bills on WhatsApp, and reminders your customers asked for.",
    photoAlt: "Groomer finishing a towel dry on a Golden Retriever in an Indian pet shop",
    video: PET_MEDIA.shopVideo,
    poster: PET_MEDIA.shopPoster,
    clinicName: "Your Pet Shop, Jaipur",
    previewTag: "Sample · Early access",
    noteLabel: "Counter note: ",
    records: [
      {
        id: "simba",
        tag: "Bill #1042",
        petName: "Simba",
        species: "Indie · 2 yrs",
        owner: "Kabir Verma",
        visitReason: "Chicken & Rice Adult Dog Food 3kg",
        time: "1:00 PM",
        status: "Bill ready",
        statusTone: "gold",
        lastVisit: "Reminders: Yes (tapped 6 Dec)",
        whatsappAction: "Bill #1042 · Total ₹1,330 · Receipt on WhatsApp",
        prescriptionNote: "3 kg = 30 days. Refill nudge set for day 27.",
        primaryAction: "Send bill",
        primaryActionDone: "Bill sent",
      },
      {
        id: "bella",
        tag: "Grooming",
        petName: "Bella",
        species: "Shih Tzu · 4 yrs",
        owner: "Priya Nair",
        visitReason: "Bath & trim",
        time: "11:30 AM",
        status: "Booked",
        statusTone: "emerald",
        lastVisit: "Prefers unscented shampoo",
        whatsappAction: "Bella is ready for pickup.",
        prescriptionNote: 'Next "grooming due" reminder in 6 weeks.',
        primaryAction: "Mark done",
        primaryActionDone: "Done",
      },
      {
        id: "oreo",
        tag: "Vaccination",
        petName: "Oreo",
        species: "Persian Cat · 3 yrs",
        owner: "Ananya Sen",
        visitReason: "Vaccination due around 20 Dec",
        time: "Reminder 17 Dec",
        status: "Reminder set",
        statusTone: "lilac",
        lastVisit: "Date noted by the shop",
        whatsappAction: "Oreo's vaccination is due around 20 Dec. Please check with your vet if unsure.",
        prescriptionNote: "Repeats only the date you noted. No medical advice.",
        primaryAction: "Edit date",
        primaryActionDone: "Saved",
      },
    ],
    reminderConsent: {
      on: {
        title: "Reminders on",
        desc: "The customer chose this.",
        previewReply: 'Kabir tapped "Yes, remind me" on 6 Dec.',
      },
      off: {
        title: "Reminders stopped",
        desc: "One tap, any time.",
        previewReply:
          'Kabir tapped "Stop reminders". Bills still arrive; reminders don\'t. Typing STOP stops everything.',
      },
    },
  },
  clinic: {
    id: "clinic",
    label: "Pet Clinic",
    status: "later",
    headline: "Calm appointments. Approved reports.",
    subcopy: "Coming later: appointment reminders and vet-approved reports on WhatsApp.",
    photoAlt: "Clinic staff checking a tablet beside a pet parent and Labrador",
    video: PET_MEDIA.clinicVideo,
    poster: PET_MEDIA.clinicPoster,
    clinicName: "Sample Vet Clinic, Pune",
    previewTag: "Sample · Coming later",
    noteLabel: "Vet note: ",
    records: [
      {
        id: "bruno",
        tag: "Appointment",
        petName: "Bruno",
        species: "Golden Retriever · 3 yrs",
        owner: "Aarav Mehta",
        visitReason: "Annual vaccination",
        time: "10:30 AM",
        status: "Booked",
        statusTone: "emerald",
        lastVisit: "29.4 kg · No allergies",
        whatsappAction: "Reminder: Bruno's appointment is tomorrow at 10:30 AM.",
        prescriptionNote: "Reminder goes the day before.",
        primaryAction: "Confirm",
        primaryActionDone: "Confirmed",
      },
      {
        id: "milo",
        tag: "Report",
        petName: "Milo",
        species: "Ginger Tabby · 2 yrs",
        owner: "Sneha Iyer",
        visitReason: "Blood test report",
        time: "2:00 PM",
        status: "Waiting for vet",
        statusTone: "gold",
        lastVisit: "4.6 kg · Sensitive tummy",
        whatsappAction: "Milo's report, approved by Dr. Kavya (PDF)",
        prescriptionNote: "Sent only after the vet approves it.",
        primaryAction: "Vet approves",
        primaryActionDone: "Approved",
      },
      {
        id: "coco",
        tag: "Request",
        petName: "Coco",
        species: "Beagle · 5 yrs",
        owner: "Rohan Kapoor",
        visitReason: "Paw dressing follow-up",
        time: "5:15 PM",
        status: "Requested",
        statusTone: "lilac",
        lastVisit: "12.1 kg",
        whatsappAction: "Your 5:15 PM visit for Coco is confirmed.",
        prescriptionNote: "Asked on WhatsApp. Staff confirms the time.",
        primaryAction: "Confirm",
        primaryActionDone: "Confirmed",
      },
    ],
    reminderConsent: {
      on: { title: "Reminders on", desc: "The pet parent chose this.", previewReply: 'Aarav tapped "Yes, remind me".' },
      off: { title: "Reminders stopped", desc: "One tap, any time.", previewReply: 'Aarav tapped "Stop reminders".' },
    },
  },
};

// ── Pricing (prices come ONLY from the live price book — see PetsPricing) ──────
export const PETS_PRICING = {
  eyebrow: "PRICING",
  title: "SmartSeller Pets: one price, WhatsApp replies included.",
  sub: "The Pets price isn't published yet, so you start with a free trial. Want WhatsApp replies only? Those plans are below.",
  /** Under the Pets card: what SmartSeller Pets is next to the WhatsApp-only plans. */
  note: "SmartSeller Pets (counter bills, pet profiles, reminders, plus WhatsApp replies) is one product with one price. Ask for a free trial inside the app. We share the price before you pay anything.",
  /** The lead card: SmartSeller Pets itself. No amount — the price isn't published
   *  (PET_TRIAL_PLAN §8); the CRM says the same in PET_PRICING_NOTE (web/lib/pets.ts). */
  pets: {
    mono: "SMARTSELLER PETS",
    name: "SmartSeller Pets",
    badge: "Free trial",
    line: "Free trial — price shared before you pay anything.",
    bullets: [
      "Counter bills sent on WhatsApp",
      "Pet profiles and reminders customers ask for",
      "WhatsApp replies to your customers, 24/7",
      "One price for everything",
    ],
    cta: "Ask for a free trial",
    ctaNote: "Sign up free, then tap Request free trial. No payment needed.",
  },
  /** The WhatsApp-only plans, below the Pets card. */
  waOnlyTitle: "Want WhatsApp replies only?",
  waOnlySub: "WhatsApp AI on its own, without the pet-shop tools. Prices are live.",
  /** The shared plan terms (lib/products.ts) plus the pets card's mono label. */
  terms: PLAN_TERMS.map((t) => ({ ...t, mono: `WHATSAPP · ${termMonthsLabel(t.billing).toUpperCase()}` })),
  perMonth: "/month",
  cta: "Start free",
  ctaNote: "Pay only when you go live",
  includesTitle: "Every WhatsApp plan includes",
  includes: [
    "Replies in English, Hindi and Hinglish",
    "10,000 messages a month, then ₹100 per 1,000",
    "Takes orders and bookings in the chat",
    "Every enquiry saved as a lead",
    "Step into any chat, any time",
  ],
  metaNote: "Each business pays Meta directly for WhatsApp conversation fees.",
  loginLead: "Already with us?",
  loginLabel: "Log in",
  failTitle: "See pricing in the app",
  failBody: "We couldn't load prices just now. Sign up free to see them, or try again.",
  retry: "Try again",
  loadingLabel: "Loading prices",
};

// ── Pilot block + footer ───────────────────────────────────────────────────────
export const HOW_IT_WORKS_STEPS: { step: string; title: string; status: PetStatus; description: string }[] = [
  {
    step: "01",
    title: "Start free today",
    status: "live",
    description:
      "Sign up, add your products and try SmartSeller in test chat. Go live on your WhatsApp number when you pick a plan.",
  },
  {
    step: "02",
    title: "Add pets, send bills",
    status: "early",
    description: "Save each customer's pets and send the counter bill on WhatsApp. Your history builds itself.",
  },
  {
    step: "03",
    title: "Reminders they asked for",
    status: "next",
    description:
      'Refill, grooming and vaccination reminders go only to customers who tapped "Yes, remind me".',
  },
];

export const PETS_PILOT = {
  title: "Start on WhatsApp today. Get pet tools first.",
  body: "Sign up free and try SmartSeller with your own products. Want pet profiles, WhatsApp bills and reminders early? Tell us about your shop.",
  startFree: "Start free",
  login: "Log in",
  pilot: "Join the pilot",
  dogAlt: "Happy Indie dog wearing a bright coral bandana",
};

export const PETS_FOOTER = {
  tagline: "WhatsApp system for pet shops in India. Clinics coming later. Part of SmartSeller.",
  privacy: "Privacy",
  terms: "Terms",
  login: "Log in",
  bySmartSeller: "by SmartSeller",
  finePrint:
    "Names and messages are samples. Pet-shop tools are in early access and may change. SmartSeller sends reminders only on dates the shop sets and gives no medical advice. Each business pays Meta directly for WhatsApp conversation fees.",
};
