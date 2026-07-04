// Demo scenario scripts for the "See SmartSeller work" showcase.
// One timeline drives BOTH panels: the customer-side demo (WhatsApp chat or the
// review landing page) and the owner-side dashboard. Every scenario is a clearly
// illustrative demo business — never presented as a real customer or testimonial.
// Copy rule: SmartSeller is the doer ("SmartSeller replies / takes the order").

export type ChatEvent =
  | { kind: "customer"; text: string; time: string }
  | { kind: "typing" }
  | { kind: "bot"; text: string; time: string };

export type DashStat = {
  label: string;
  before: number;
  after: number;
  money?: boolean;
};

export type DashRow = {
  title: string;
  sub: string;
};

export type Scenario = {
  id: "salon" | "boutique" | "review";
  label: string;
  demo: "whatsapp" | "review";
  /** WhatsApp header contact (the customer) — or the business name on the review page. */
  contactName: string;
  /**
   * delays[i] = ms before event i appears (after the previous one).
   * The timeline step goes 0..delays.length; event i is visible when step >= i + 1.
   * Pacing rule: an event must stay the newest thing on screen long enough to be
   * read — ~200ms per word + ~600ms per beat — before the next event replaces it.
   */
  delays: number[];
  /** Event index whose reveal updates the dashboard (order lands, stat ticks). */
  outcomeIndex: number;
  chat?: ChatEvent[];
  review?: {
    question: string;
    draft: string;
    footnote: string;
  };
  dash: {
    business: string;
    stats: DashStat[];
    listTitle: string;
    baseRows: DashRow[];
    newRow: DashRow & { tag: string };
    /** When set, the list header shows "N need a reply" → clears at the outcome. */
    needsReplyBefore?: number;
  };
};

export const SCENARIOS: Scenario[] = [
  {
    id: "salon",
    label: "Salon booking",
    demo: "whatsapp",
    contactName: "Priya",
    delays: [700, 900, 1600, 3800, 700, 1500, 1200],
    outcomeIndex: 6,
    chat: [
      { kind: "customer", text: "Hi! Do you have bridal packages? What’s the price? 💍", time: "11:02" },
      { kind: "typing" },
      {
        kind: "bot",
        text:
          "Hello! 👋 Yes — our bridal packages:\n\n💄 Bridal Makeup — ₹6,999\n✨ Bridal Glow Facial — ₹899\n💇 Hair & Styling — ₹499\n\nWould you like to book a slot?",
        time: "11:02",
      },
      { kind: "customer", text: "Book Bridal Makeup for Saturday, 11 am please", time: "11:03" },
      { kind: "typing" },
      {
        kind: "bot",
        text:
          "Done ✅ Bridal Makeup — Saturday, 11:00 AM.\n\nSee you Saturday at Glow Salon! 💜",
        time: "11:03",
      },
    ],
    dash: {
      business: "Glow Salon · Jaipur",
      stats: [
        { label: "Bookings today", before: 6, after: 7 },
        { label: "Revenue today", before: 18400, after: 25399, money: true },
        { label: "New customers", before: 3, after: 4 },
      ],
      listTitle: "Today’s bookings",
      baseRows: [
        { title: "Hair Spa — Neha", sub: "2:30 PM · ₹1,499" },
        { title: "Facial & Glow — Anjali", sub: "4:00 PM · ₹899" },
      ],
      newRow: {
        title: "Bridal Makeup — Priya",
        sub: "Sat, 11:00 AM · ₹6,999",
        tag: "Booked by SmartSeller",
      },
      needsReplyBefore: 1,
    },
  },
  {
    id: "boutique",
    label: "Boutique order",
    demo: "whatsapp",
    contactName: "Aman",
    delays: [700, 800, 1600, 3200, 700, 1500, 1200],
    outcomeIndex: 6,
    chat: [
      { kind: "customer", text: "Hi, is the block-print kurta available in size M?", time: "6:41" },
      { kind: "typing" },
      {
        kind: "bot",
        text:
          "Yes, in stock! 🧵\n\nHand Block-Print Kurta (Indigo)\n₹1,299 · Sizes S / M / L\n\nShall I place the order for size M?",
        time: "6:41",
      },
      { kind: "customer", text: "Yes! 1 please — cash on delivery", time: "6:42" },
      { kind: "typing" },
      {
        kind: "bot",
        text:
          "Order confirmed ✅\n\n#1042 · Block-Print Kurta (M) — ₹1,299, cash on delivery.\n\nI’ll message you the moment it ships. Thank you! 🙏",
        time: "6:42",
      },
    ],
    dash: {
      business: "Indigo Threads · Surat",
      stats: [
        { label: "Orders today", before: 11, after: 12 },
        { label: "Revenue today", before: 14150, after: 15449, money: true },
        { label: "New customers", before: 4, after: 5 },
      ],
      listTitle: "Latest orders",
      baseRows: [
        { title: "#1041 · Cotton Saree — Kavita", sub: "Paid online · ₹2,499" },
        { title: "#1040 · Kurta Set — Rohan", sub: "Shipped · ₹1,799" },
      ],
      newRow: {
        title: "#1042 · Block-Print Kurta (M) — Aman",
        sub: "Cash on delivery · ₹1,299",
        tag: "Taken by SmartSeller",
      },
      needsReplyBefore: 1,
    },
  },
  {
    id: "review",
    label: "Review collected",
    demo: "review",
    contactName: "Ambar Café",
    delays: [700, 1000, 1700, 4400, 1200],
    outcomeIndex: 4,
    review: {
      question: "How was your visit today?",
      draft:
        "Lovely coffee and quick, friendly service — the almond croissant is a must-try. Cosy place, will be back!",
      footnote:
        "Had a rough day? 1–3★ never goes public — it reaches the owner as private feedback instead.",
    },
    dash: {
      business: "Ambar Café · Indore",
      stats: [
        { label: "Google reviews", before: 38, after: 39 },
        { label: "5★ this month", before: 9, after: 10 },
        { label: "Private feedback", before: 2, after: 2 },
      ],
      listTitle: "Latest reviews",
      baseRows: [
        { title: "★★★★☆ “Great coffee, cosy corners”", sub: "Posted to Google · Tue" },
        { title: "★★☆☆☆ “Waited a bit too long…”", sub: "Private feedback — only you see this" },
      ],
      newRow: {
        title: "★★★★★ “The almond croissant is a must-try”",
        sub: "Posted to Google · just now",
        tag: "Collected via QR",
      },
    },
  },
];
