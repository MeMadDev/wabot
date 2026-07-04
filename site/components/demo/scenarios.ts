// Demo scenario scripts for the "See SmartSeller work" showcase — one tab per
// pillar (Online Store · WhatsApp · Instagram · Reviews · Marketing). One
// timeline drives BOTH panels: the customer-side demo (storefront / WhatsApp /
// Instagram DM / review page / received broadcast) and the owner-side dashboard.
// Every scenario is a clearly illustrative demo business — never presented as a
// real customer or testimonial. Instagram + Marketing are coming-soon products
// and carry `soon: true` (a visible "Soon" chip on their tabs).
// Copy rule: SmartSeller is the doer ("SmartSeller replies / takes the order").

export type ChatEvent =
  | { kind: "customer"; text: string; time: string }
  | { kind: "typing" }
  | {
      kind: "bot";
      text: string;
      time: string;
      /** Renders the message as a WhatsApp template card (Marketing broadcast). */
      template?: { header: string; cta: string };
    };

export type DashStat = {
  label: string;
  before: number;
  after: number;
  /** Optional intermediate value shown once `midIndex` lands (campaign "sent"). */
  mid?: number;
  money?: boolean;
};

export type DashRow = {
  title: string;
  sub: string;
};

/** The Online Store customer-side script (mini storefront on the demo phone). */
export type StoreScript = {
  url: string;
  shopName: string;
  tagline: string;
  items: { emoji: string; name: string; price: string; tint: string }[];
  /** Index of the item that gets bought during the demo. */
  featured: number;
  /** Quick-view + checkout details for the featured item. */
  variant: string;
  total: string;
  confirmTitle: string;
  confirmSub: string;
  confirmNote: string;
};

export type Scenario = {
  id: "store" | "whatsapp" | "instagram" | "reviews" | "marketing";
  label: string;
  demo: "storefront" | "whatsapp" | "instagram" | "review" | "broadcast";
  /** Coming-soon pillar → the tab carries a visible "Soon" chip. */
  soon?: boolean;
  /** WhatsApp/IG header contact — or the business name on the review page. */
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
  /** Optional earlier event index for a first stat tick (campaign "48 sent"). */
  midIndex?: number;
  chat?: ChatEvent[];
  store?: StoreScript;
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
  // 1 — Website pillar (LIVE): the storefront takes a paid order on its own.
  {
    id: "store",
    label: "Online Store",
    demo: "storefront",
    contactName: "Indigo Threads",
    // events: 0 product quick-view · 1 added to cart · 2 checkout · 3 paid ✓
    delays: [1300, 1700, 1800, 1800],
    outcomeIndex: 3,
    store: {
      url: "indigothreads.smartseller.in",
      shopName: "Indigo Threads",
      tagline: "Hand block-printed clothing · Surat",
      items: [
        { emoji: "🧵", name: "Block-Print Kurta", price: "₹1,299", tint: "from-indigo-100 to-violet-100" },
        { emoji: "🥻", name: "Cotton Saree", price: "₹2,499", tint: "from-rose-100 to-orange-100" },
        { emoji: "🧣", name: "Dupatta Set", price: "₹799", tint: "from-amber-100 to-rose-100" },
        { emoji: "👗", name: "Kurta Set", price: "₹1,799", tint: "from-violet-100 to-indigo-100" },
      ],
      featured: 0,
      variant: "Size M · Indigo",
      total: "₹1,299",
      confirmTitle: "Order confirmed 🎉",
      confirmSub: "#1043 · ₹1,299 paid online",
      confirmNote: "WhatsApp order updates go out automatically",
    },
    dash: {
      business: "Indigo Threads · Surat",
      stats: [
        { label: "Orders today", before: 11, after: 12 },
        { label: "Revenue today", before: 14150, after: 15449, money: true },
        { label: "New customers", before: 4, after: 5 },
      ],
      listTitle: "Latest orders",
      baseRows: [
        { title: "#1042 · Cotton Saree — Kavita", sub: "Paid online · ₹2,499" },
        { title: "#1041 · Kurta Set — Rohan", sub: "Shipped · ₹1,799" },
      ],
      newRow: {
        title: "#1043 · Block-Print Kurta (M) — Riya",
        sub: "Paid online · ₹1,299",
        tag: "Sold on your website",
      },
    },
  },

  // 2 — WhatsApp pillar (LIVE): the beloved salon-booking chat. Unchanged.
  {
    id: "whatsapp",
    label: "WhatsApp",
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

  // 3 — Instagram pillar (COMING SOON): a follower enquires from a reel; the
  // demo is enquiry CAPTURE (a lead landing in the CRM), not an order.
  {
    id: "instagram",
    label: "Instagram",
    demo: "instagram",
    soon: true,
    contactName: "sana_k",
    delays: [700, 900, 1700, 4200, 800, 1500, 1200],
    outcomeIndex: 6,
    chat: [
      {
        kind: "customer",
        text: "Saw the lehenga in your reel 😍 Is it available? Can I come see it on Saturday?",
        time: "2:14 PM",
      },
      { kind: "typing" },
      {
        kind: "bot",
        text:
          "Hi Sana! 💜 Yes — the Banarasi Lehenga (₹8,499) is in the store right now. Saturday works, we’re open 11 AM–8 PM. Want me to set it aside for you?",
        time: "2:14 PM",
      },
      { kind: "customer", text: "Yes please! I’ll come around 4 🙌", time: "2:16 PM" },
      { kind: "typing" },
      {
        kind: "bot",
        text:
          "Done ✅ It’s set aside under your name for Saturday, 4 PM. See you at Meera Boutique, MG Road! 📍",
        time: "2:16 PM",
      },
    ],
    dash: {
      business: "Meera Boutique · Jaipur",
      stats: [
        { label: "Enquiries today", before: 4, after: 5 },
        { label: "New leads", before: 2, after: 3 },
        { label: "DMs handled", before: 26, after: 27 },
      ],
      listTitle: "Latest enquiries",
      baseRows: [
        { title: "Kundan set price — Ritu", sub: "Instagram DM · replied 1:48 PM" },
        { title: "Silk saree colours — Farah", sub: "WhatsApp · replied 12:30 PM" },
      ],
      newRow: {
        title: "Enquiry · Banarasi Lehenga — Sana",
        sub: "Visiting Saturday, 4 PM · set aside",
        tag: "Captured by SmartSeller",
      },
      needsReplyBefore: 1,
    },
  },

  // 4 — Reviews pillar (LIVE): QR → stars → drafted review → Google. Unchanged.
  {
    id: "reviews",
    label: "Reviews",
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

  // 5 — Marketing pillar (COMING SOON): the OWNER initiates — a festive
  // broadcast lands on a customer's phone; the campaign card + revenue climb
  // in the dashboard. Final delay = the campaign-results beat (no chat event).
  {
    id: "marketing",
    label: "Marketing",
    demo: "broadcast",
    soon: true,
    contactName: "Indigo Threads",
    delays: [800, 3400, 900, 1600, 1400],
    outcomeIndex: 4,
    midIndex: 0,
    chat: [
      {
        kind: "bot",
        text:
          "Festive sale at Indigo Threads ✨\n\n10% off everything this weekend — sarees, kurtas & more. Reply to grab yours before Sunday!",
        time: "10:00",
        template: { header: "🪔", cta: "Order now" },
      },
      { kind: "customer", text: "10% off! 😍 Is the mustard kurta set available in size M?", time: "10:04" },
      { kind: "typing" },
      {
        kind: "bot",
        text:
          "Yes Kavita! Mustard Kurta Set (M) — ₹1,799 → ₹1,619 with your festive 10% off. Shall I place the order? 🧵",
        time: "10:04",
      },
    ],
    dash: {
      business: "Indigo Threads · Surat",
      stats: [
        { label: "Messages sent", before: 0, mid: 48, after: 48 },
        { label: "Replies", before: 0, after: 12 },
        { label: "Campaign revenue", before: 0, after: 5820, money: true },
      ],
      listTitle: "Campaigns",
      baseRows: [
        { title: "New arrivals — silk sarees", sub: "Last week · 51 sent · 9 replies" },
        { title: "Restock — block-print kurtas", sub: "2 weeks ago · 43 sent · 7 replies" },
      ],
      newRow: {
        title: "Diwali offer — festive sale",
        sub: "Sent to 48 customers · 12 replies",
        tag: "Sent by SmartSeller",
      },
    },
  },
];
