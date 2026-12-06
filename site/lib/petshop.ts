// Copy for the /pet-shop concept page (vertical #1 — see docs/plans/PETSHOP_PLAN.md).
// The product is not live: every message here is an example with sample names.
import { SUPPORT_MAILTO } from "./config";

export type ChatLang = "en" | "hi";

const PILOT_SUBJECT = "Pet shop pilot";
const PILOT_BODY =
  "Shop name:\nCity:\nWhatsApp number:\nAbout how many regular customers:\n";

export const PILOT_MAILTO = `${SUPPORT_MAILTO}?subject=${encodeURIComponent(
  PILOT_SUBJECT,
)}&body=${encodeURIComponent(PILOT_BODY)}`;

export const PETSHOP_HERO = {
  pill: "Coming soon · Concept preview",
  titleBefore: "Know when your ",
  titleEmphasis: "regulars",
  titleAfter: " need pet food again.",
  sub: "We're building a simple system for pet shops. Send the bill on WhatsApp, and your customers get a reminder when the food is likely running low, when grooming is due, and when a care date you noted comes up. It isn't available yet. We're trying it with a few shops first.",
  primaryCta: "Join the pilot list",
  secondaryCta: "Try WhatsApp AI free",
  proof: "No app for your customers · No new machine at the counter · Everything happens on WhatsApp",
};

export const PETSHOP_STEPS_HEADING = {
  eyebrow: "How it will work",
  title: "Four moments, all on WhatsApp",
  sub: "What your customer would see on their phone. These are examples with sample names. The wording may change before launch.",
};

export const CHAT_SHOP_NAME = "Your Pet Shop";

export type ChatItem =
  | {
      kind: "bubble";
      text: Record<ChatLang, string>;
      footer?: string;
      time: string;
      buttons: string[];
    }
  | { kind: "date"; label: string };

type PetShopStep = {
  title: string;
  body: string;
  note: string;
  chat: ChatItem[];
};

export const PETSHOP_STEPS: PetShopStep[] = [
  {
    title: "The bill goes on WhatsApp.",
    body: "Tap the items, type the customer's number, send. Your customer gets a clean receipt on their phone, and you build a record of who buys what, with no machine at the counter.",
    note: "A simple receipt, not a GST invoice. Reminders start only if the customer taps “Yes, remind me”.",
    chat: [
      {
        kind: "bubble",
        text: {
          en: "Thanks for shopping at Your Pet Shop! Bill #1042, 6 Dec: Adult dog food 10 kg · Chew sticks ×2. Total ₹3,640.",
          hi: "Your Pet Shop se kharidari ke liye shukriya! Bill #1042, 6 Dec: Adult dog food 10 kg · Chew sticks ×2. Total ₹3,640.",
        },
        footer: "Receipt — not a tax invoice",
        time: "18:05",
        buttons: ["Yes, remind me"],
      },
    ],
  },
  {
    title: "A nudge when the food may be running low.",
    body: "You set how long a bag usually lasts (“10 kg = 45 days”). Around then, your customer gets a friendly reminder from your shop.",
    note: "It's a nudge, not an order. If they reply, the chat comes to your WhatsApp inbox and you take it from there.",
    chat: [
      {
        kind: "bubble",
        text: {
          en: "Hi Priya, Bruno's adult dog food may be running low soon. Drop by Your Pet Shop or reply here if you need some.",
          hi: "Namaste Priya, Bruno ka adult dog food jaldi khatam ho sakta hai. Zaroorat ho to Your Pet Shop aayein ya yahin reply karein.",
        },
        footer: "Reply STOP to stop reminders",
        time: "10:00",
        buttons: ["Remind later", "Stop reminders"],
      },
    ],
  },
  {
    title: "Grooming, booked and remembered.",
    body: "Customers ask for a slot and you confirm it. They get a confirmation, and a reminder the day before.",
    note: "When you mark grooming done, the next “grooming due” reminder is set for later.",
    chat: [
      {
        kind: "bubble",
        text: {
          en: "✅ Bruno's grooming is booked for Saturday at 11:00 am at Your Pet Shop.",
          hi: "✅ Bruno ki grooming Saturday, 11 baje pakki.",
        },
        time: "12:30",
        buttons: ["Change time", "Cancel booking"],
      },
      { kind: "date", label: "Friday" },
      {
        kind: "bubble",
        text: {
          en: "Reminder: Bruno's grooming is tomorrow at 11:00 am, Your Pet Shop.",
          hi: "Yaad dilana: kal 11 baje Bruno ki grooming hai.",
        },
        time: "10:00",
        buttons: ["I'll come", "Change time", "Cancel booking"],
      },
    ],
  },
  {
    title: "Care reminders on the dates you note.",
    body: "Note a vaccination, deworming or check-up date for a pet, and your customer is reminded a few days before.",
    note: "It only repeats the date you noted. No medical advice, ever. It always says “check with your vet”.",
    chat: [
      {
        kind: "bubble",
        text: {
          en: "Priya, Bruno's vaccination is due around 20 Dec, as noted by Your Pet Shop. Please check with your vet if unsure.",
          hi: "Priya ji, Bruno ka vaccination 20 Dec ke aas-paas due hai, Your Pet Shop ke record ke hisaab se. Koi doubt ho to apne vet se poochh lein.",
        },
        footer: "Reply STOP to stop reminders",
        time: "10:00",
        buttons: ["Got it", "Remind later", "Stop reminders"],
      },
    ],
  },
];

export const PETSHOP_EXPECT = {
  eyebrow: "What to expect",
  title: "Simple on purpose",
  cards: [
    { title: "Just WhatsApp for your customers.", body: "No app to download, nothing to sign up for." },
    { title: "Your phone or laptop.", body: "No printer, scanner or billing machine needed." },
    {
      title: "A receipt, not a tax invoice.",
      body: "If you're GST-registered, keep using your GST bill as you do today.",
    },
    {
      title: "Your customers stay in control.",
      body: "They choose to get reminders and can stop them any time with one tap.",
    },
  ],
  smallPrint:
    "This will be its own plan, separate from WhatsApp AI. We'll share the price after the pilot. WhatsApp's own message fees are paid by the shop directly to Meta, same as WhatsApp AI today.",
};

export const PETSHOP_CLOSE = {
  title: "Run a pet shop? Help us shape it.",
  body: "We're starting with a few shops. Tell us a little about yours and we'll get in touch when the pilot opens.",
  liveNote:
    "WhatsApp AI is live today. It answers your customers' messages with your exact prices, and you can step in any time.",
  footnote:
    "Concept preview. Messages shown are examples with sample names; features and wording may change before launch. SmartSeller sends reminders on dates the shop sets. It does not give medical advice.",
};
