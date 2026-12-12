"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { QRCodeCanvas } from "qrcode.react";
import { api, primaryBot, storeUrl, type ActivationEvent, type BotConfig, type DashboardStats, type EditableSite, type Order, type CustomerSummary } from "@/lib/api";
import { deriveOwned, whatsappLive } from "@/lib/entitlements";
import { fetchLiveStatuses, PRODUCT_MAP, type ProductSku, type ProductStatus } from "@/lib/products";
import { hasVisitedTestChat } from "@/lib/onboarding/useOnboarding";
import { contactShortLabel } from "@/lib/customerDisplay";
import { supabase } from "@/lib/supabase";
import DailyBrief from "@/components/DailyBrief";
import Alert from "@/components/Alert";
import PublishModal from "@/components/website/editor/PublishModal";
import Celebrate, { shouldCelebrate, markCelebrated } from "@/components/Celebrate";
import WatchHowChip from "@/components/onboarding/WatchHowChip";
import { useVertical } from "@/components/VerticalProvider";
import { PET_HOME } from "@/lib/pets";
import { botHref, connectOrSetupHref } from "@/lib/connectWhatsApp";
import { SETUP_HREF } from "@/lib/config";

/* ── Today's Pulse tile ─────────────────────────────────────────────────── */
function PulseTile({
  label,
  value,
  sub,
  href,
  accent,
}: {
  label: string;
  value: string;
  sub?: string;
  href?: string;
  accent?: boolean;
}) {
  const inner = (
    <div
      className="h-full rounded-2xl px-4 py-3 transition-all"
      style={{
        backgroundColor: accent ? "var(--brand-soft)" : "var(--bg-card)",
        border: `1px solid ${accent ? "rgba(84, 72, 217,0.25)" : "var(--border)"}`,
      }}
    >
      <p className="text-[11px] uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</p>
      <p className="mt-0.5 text-2xl font-bold tabular-nums" style={{ color: accent ? "var(--brand)" : "var(--text-primary)" }}>{value}</p>
      {sub && <p className="line-clamp-2 text-[11px]" style={{ color: "var(--text-muted)" }}>{sub}</p>}
    </div>
  );
  return href ? <Link href={href} className="block">{inner}</Link> : inner;
}

/* ── Activation checklist (WEBSITE_V4 S7 §2) ─────────────────────────────── */
// Aimed at the FIRST ORDER, not "complete setup": a progress ring + 3 steps, with a
// collapsed "after your first order" group for later polish.
type ActStep = {
  key: string;
  title: string;
  done: boolean;
  cta?: { label: string; href?: string; onClick?: () => void };
  node?: React.ReactNode; // sub-row: the two-dot progress, a COD helper, or the share kit
};

function ProgressRing({ done, total }: { done: number; total: number }) {
  const r = 26;
  const c = 2 * Math.PI * r;
  const pct = total ? done / total : 0;
  const complete = total > 0 && done >= total;
  return (
    <svg width="64" height="64" viewBox="0 0 64 64" className="shrink-0" aria-hidden>
      <circle cx="32" cy="32" r={r} fill="none" stroke="var(--bg-hover)" strokeWidth="6" />
      <circle
        cx="32" cy="32" r={r} fill="none"
        stroke={complete ? "var(--emerald)" : "var(--brand)"} strokeWidth="6" strokeLinecap="round"
        strokeDasharray={c} strokeDashoffset={c * (1 - pct)}
        transform="rotate(-90 32 32)" style={{ transition: "stroke-dashoffset .5s ease" }}
      />
      <text x="32" y="33" textAnchor="middle" dominantBaseline="middle" style={{ fontSize: complete ? 20 : 15, fontWeight: 700, fill: complete ? "var(--emerald)" : "var(--text-primary)" }}>
        {complete ? "✓" : `${done}/${total}`}
      </text>
    </svg>
  );
}

function Check({ done }: { done: boolean }) {
  return (
    <span
      className="grid h-5 w-5 shrink-0 place-items-center rounded-full text-[10px] font-bold"
      style={done ? { backgroundColor: "var(--emerald)", color: "#fff" } : { border: "1.5px solid var(--border)", color: "var(--text-muted)" }}
    >
      {done ? "✓" : ""}
    </span>
  );
}

function StepRow({ step }: { step: ActStep }) {
  const inner = (
    <div className="flex min-h-11 items-center gap-3 rounded-xl px-3 py-2.5 transition-all hover:opacity-95" style={{ backgroundColor: "var(--bg-hover)" }}>
      <Check done={step.done} />
      <div className="min-w-0 flex-1">
        <span className="block text-sm" style={{ color: step.done ? "var(--text-muted)" : "var(--text-secondary)" }}>{step.title}</span>
        {step.node}
      </div>
      {step.cta && <span className="shrink-0 text-xs font-semibold" style={{ color: "var(--brand)" }}>{step.cta.label} →</span>}
    </div>
  );
  if (step.cta?.href) return <Link href={step.cta.href} className="block">{inner}</Link>;
  if (step.cta?.onClick) return <button onClick={step.cta.onClick} className="block w-full text-left">{inner}</button>;
  return inner;
}

function ActivationChecklist({
  steps,
  deferred,
  title,
  subtitle,
  className = "",
}: {
  steps: ActStep[];
  deferred: { label: string; href: string }[];
  title: string;
  subtitle: string;
  className?: string;
}) {
  const done = steps.filter((s) => s.done).length;
  const [openDeferred, setOpenDeferred] = useState(false);
  return (
    <div className={`rounded-2xl p-4 sm:p-5 ${className}`} style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="flex flex-col items-center gap-3 text-center sm:flex-row sm:gap-4 sm:text-left">
        <ProgressRing done={done} total={steps.length} />
        <div className="min-w-0">
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
            {title}
          </h2>
          <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>
            {subtitle}
          </p>
        </div>
      </div>

      <div className="mt-4 space-y-2">
        {steps.map((s) => <StepRow key={s.key} step={s} />)}
      </div>

      {deferred.length > 0 && (
        <div className="mt-3 border-t pt-3" style={{ borderColor: "var(--border)" }}>
          <button onClick={() => setOpenDeferred((v) => !v)} className="flex w-full items-center justify-between text-xs font-semibold" style={{ color: "var(--text-muted)" }}>
            <span>After your first order</span>
            <span>{openDeferred ? "▲" : "▼"}</span>
          </button>
          {openDeferred && (
            <div className="mt-2 space-y-2">
              {deferred.map((d) => (
                <Link key={d.label} href={d.href} className="flex min-h-11 items-center gap-3 rounded-xl px-3 py-2.5 transition-all hover:opacity-90 sm:min-h-0" style={{ backgroundColor: "var(--bg-hover)" }}>
                  <span className="h-2 w-2 shrink-0 rounded-full" style={{ border: "1.5px solid var(--border)" }} />
                  <span className="flex-1 text-sm" style={{ color: "var(--text-secondary)" }}>{d.label}</span>
                  <span className="shrink-0 text-xs font-semibold" style={{ color: "var(--brand)" }}>→</span>
                </Link>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

/* ── Share kit for the "go live" step — store link by default, any link on demand ─ */
function ShareRow({ link, shareText = "Shop with us:" }: { link: string; shareText?: string }) {
  const [copied, setCopied] = useState(false);
  const [showQr, setShowQr] = useState(false);
  const copy = () => { navigator.clipboard?.writeText(link); setCopied(true); setTimeout(() => setCopied(false), 2000); };
  const waShare = link ? `https://wa.me/?text=${encodeURIComponent(`${shareText} ${link}`)}` : "";
  const btn = "inline-flex min-h-11 items-center justify-center rounded-lg px-3 py-1.5 text-xs font-semibold sm:min-h-0";
  return (
    <div className="mt-2 space-y-2" onClick={(e) => e.stopPropagation()}>
      <div className="flex flex-wrap items-center gap-2">
        <button onClick={copy} className={btn} style={{ backgroundColor: copied ? "var(--emerald)" : "var(--bg-card)", color: copied ? "#fff" : "var(--text-secondary)", border: "1px solid var(--border)" }}>{copied ? "Copied ✓" : "Copy link"}</button>
        {waShare && <a href={waShare} target="_blank" rel="noreferrer" className={btn} style={{ backgroundColor: "#25D366", color: "#fff" }}>WhatsApp</a>}
        <button onClick={() => setShowQr((v) => !v)} className={btn} style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>{showQr ? "Hide QR" : "QR"}</button>
      </div>
      {showQr && link && (
        <div className="rounded-xl bg-white p-2.5 w-fit"><QRCodeCanvas value={link} size={132} marginSize={2} level="M" /></div>
      )}
    </div>
  );
}

/* ── Share icon button (copy-on-tap) ────────────────────────────────────── */
function ShareButton({
  label,
  copied,
  onClick,
  icon,
}: {
  label: string;
  copied: boolean;
  onClick: () => void;
  icon: React.ReactNode;
}) {
  return (
    <button
      onClick={onClick}
      title={copied ? "Copied" : `Copy ${label}`}
      aria-label={copied ? "Copied" : `Copy ${label}`}
      className="grid h-11 w-11 place-items-center rounded-xl transition-all hover:opacity-90"
      style={{
        backgroundColor: "var(--bg-card)",
        border: `1px solid ${copied ? "#10b981" : "var(--border)"}`,
        color: copied ? "#10b981" : "var(--text-secondary)",
      }}
    >
      {copied ? (
        <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
          <path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" />
        </svg>
      ) : icon}
    </button>
  );
}

/* ── relative time for the activity feed ────────────────────────────────── */
function timeAgo(ms: number): string {
  const s = Math.max(0, (Date.now() - ms) / 1000);
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  if (s < 7 * 86400) return `${Math.floor(s / 86400)}d ago`;
  return new Date(ms).toLocaleDateString("en-IN", { day: "numeric", month: "short" });
}

/* ── page ────────────────────────────────────────────────────────────────── */
// Pet mode's home is Today (/pet); the dashboard below is the standard CRM's. Nothing
// renders until the cached vertical is read (before first paint), so a pet user's
// reload never fires the dashboard's requests on the way to /pet.
export default function Home() {
  const { isPet, ready } = useVertical();
  const router = useRouter();
  useEffect(() => {
    if (isPet) router.replace(PET_HOME);
  }, [isPet, router]);
  return !ready || isPet ? null : <Dashboard />;
}

function Dashboard() {
  const [bots, setBots] = useState<BotConfig[] | null>(null);
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [site, setSite] = useState<EditableSite | null>(null);
  const [ordersData, setOrders] = useState<Order[] | null>(null);
  const [customers, setCustomers] = useState<CustomerSummary[]>([]);
  const [userName, setUserName] = useState<string>("there");
  const [businessName, setBusinessName] = useState<string>("");
  const [wsId, setWsId] = useState<string>("");
  const [isAdmin, setIsAdmin] = useState(false);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [showAllTodos, setShowAllTodos] = useState(false);

  // Which channels this workspace subscribed to — drives WHICH activation journey
  // we show (a WhatsApp-only user must never see "build your online store"). Same
  // rule as the Sidebar (R1). null = still loading (anti-flash gate below).
  const [owned, setOwned] = useState<Set<string> | null>(null);
  const [repConnected, setRepConnected] = useState(false); // reviews: Google link set
  const [repHasReview, setRepHasReview] = useState(false); // reviews: at least one response
  // Price-book status per SKU: a channel only drives the journey once it is LIVE, so a
  // coming-soon product (e.g. Website in Phase 1) reappears here the day it goes live.
  const [liveStatus, setLiveStatus] = useState<Record<string, ProductStatus> | null>(null);
  const [waPaid, setWaPaid] = useState(false); // WhatsApp live (paid or admin-granted), not just test
  const [hasBroadcast, setHasBroadcast] = useState(false);
  const [testedChat, setTestedChat] = useState(false);
  const [wsLoaded, setWsLoaded] = useState(false);
  // Today's numbers (bots, stats, orders) failed: an error card with Try again replaces
  // the endless skeletons and the "—" tiles that looked like a slow load.
  const [todayErr, setTodayErr] = useState(false);

  // Celebrations (§2.3). Once-only is SERVER-authoritative: the activation ladder's
  // `celebrate[]` drives the confetti, we ack each so it never replays. localStorage is
  // only the fallback when GET /api/activation errors.
  const [confetti, setConfetti] = useState(false);
  const [firstOrder, setFirstOrder] = useState<{ amount: number; name: string } | null>(null);
  const [goLiveBanner, setGoLiveBanner] = useState<{ business: string; slug: string } | null>(null);
  const [showPublish, setShowPublish] = useState(false);
  const [celebrate, setCelebrate] = useState<ActivationEvent[]>([]);
  const [activationLoaded, setActivationLoaded] = useState(false);
  const [activationErr, setActivationErr] = useState(false);
  const firedRef = useRef<Set<string>>(new Set()); // guards each celebration to once per mount

  const copyLink = (key: string, text: string) => {
    navigator.clipboard?.writeText(text);
    setCopiedKey(key);
    setTimeout(() => setCopiedKey(null), 2000);
  };

  // Derive the owned channels (test/active/past_due; all_access unlocks the trio) and,
  // only when reviews is owned, the two reputation signals. Fallback on error/empty =
  // {whatsapp, website} so we never paint an empty checklist. Re-runnable so a seeded
  // entitlement or a go-live purchase re-derives the journey without a manual refresh.
  const loadOwned = useCallback(() => {
    api.myProducts()
      .then((r) => {
        const derived = deriveOwned(r.entitlements);
        setWaPaid(whatsappLive(r.entitlements));
        // The no-journey fallback is applied at render time, filtered by live status.
        setOwned(derived);
        if (derived.has("reviews")) {
          api.getReputation().then((c) => setRepConnected(c.connected)).catch(() => {});
          api.listReputation().then((rr) => setRepHasReview((rr.stats?.responses ?? 0) > 0)).catch(() => {});
        }
      })
      .catch(() => setOwned(new Set()));
  }, []);

  const loadToday = useCallback(() => {
    setTodayErr(false);
    const failed = () => setTodayErr(true);
    api.listBots().then(setBots).catch(failed);
    api.dashboardStats().then(setStats).catch(failed);
    api.listOrders().then(setOrders).catch(failed);
    api.listCustomers().then(setCustomers).catch(() => {});
  }, []);

  useEffect(() => {
    loadToday();
    api.getWebsite().then(setSite).catch(() => {});
    api.adminMe().then((me) => setIsAdmin(me.is_admin)).catch(() => {});
    loadOwned();
    fetchLiveStatuses().then(setLiveStatus);
    api.listCampaigns().then((cs) => setHasBroadcast((cs ?? []).some((c) => c.status !== "draft"))).catch(() => {});
    window.addEventListener("entitlements:updated", loadOwned);
    supabase.auth.getSession().then(({ data }) => {
      const user = data.session?.user;
      if (user?.id) setTestedChat(hasVisitedTestChat(user.id));
      const meta = (user?.user_metadata ?? {}) as { business_name?: string; full_name?: string; name?: string };
      // Greeting fallback chain: workspace name → the person's name → email prefix.
      const personName = (meta.full_name || meta.name || "").trim();
      if (personName) setUserName(personName);
      else if (user?.email) setUserName(user.email.split("@")[0]);
      const metaName = meta.business_name?.trim();
      api.getWorkspace().then((ws) => {
        setWsId(ws.id);
        if (ws.name) {
          setBusinessName(ws.name);
        } else if (metaName) {
          setBusinessName(metaName);
          api.updateWorkspace({ name: metaName }).catch(() => {});
        }
      }).catch(() => {}).finally(() => setWsLoaded(true));
    });
    // Server activation ladder → the once-only celebration list (published + first_order).
    // On error, fall back to the localStorage guard (below) so a blip doesn't swallow it.
    api.getActivation()
      .then((l) => { setCelebrate(l.celebrate); setActivationLoaded(true); })
      .catch(() => { setActivationErr(true); setActivationLoaded(true); });
    return () => window.removeEventListener("entitlements:updated", loadOwned);
  }, [loadOwned, loadToday]);

  const bot = bots
    ? primaryBot(bots)
    : null;
  const botId = bot?.id;
  const notConnected = !bot?.phone_number_id || bot.phone_number_id.startsWith("REPLACE_");

  const origin = typeof window !== "undefined" ? window.location.origin : "";
  const chatLink = botId ? `${origin}/chat/${botId}` : "";
  const websiteLink = site?.published && site.slug ? storeUrl(site.slug) : "";
  const waNumber = (bot?.whatsapp_number ?? "").replace(/\D/g, "");
  const waLink = waNumber ? `https://wa.me/${waNumber}` : "";

  const ordersLoading = ordersData === null;
  const orders = ordersData ?? [];

  // Anti-flash: the checklist/todos only paint once entitlements are known, so the
  // wrong journey never appears.
  const loaded = bots !== null && stats !== null && owned !== null && liveStatus !== null;
  // For sale = lib/pricing saleStatus (via fetchLiveStatuses); a live WhatsApp plan counts as live.
  const isLive = (sku: ProductSku) => (sku === "whatsapp" && waPaid) || (liveStatus?.[sku] ?? PRODUCT_MAP[sku].status) === "live";
  // Journey channels = owned AND live. Fall back (no owned journey channel, e.g. an
  // all_access test grant alone) to whichever commerce channels are live, so the
  // checklist is never empty and never pushes a coming-soon product.
  const journey: ProductSku[] = ["whatsapp", "website", "reviews"];
  const ownedLive = new Set(journey.filter((s) => owned?.has(s) && isLive(s)));
  const ownedSet = ownedLive.size > 0
    ? ownedLive
    : new Set((["whatsapp", "website"] as ProductSku[]).filter(isLive));
  const ownsWebsite = ownedSet.has("website");
  const ownsWhatsapp = ownedSet.has("whatsapp");
  const ownsReviews = ownedSet.has("reviews");
  const commerceOwned = ownsWebsite || ownsWhatsapp;

  const needsReply = stats?.needs_reply ?? 0;
  type Todo = { key: string; text: string; href: string; cta: string; tone: "urgent" | "golive" | "setup" };
  const todos: Todo[] = [];
  if (loaded) {
    if (ownsWhatsapp && !bot) {
      todos.push({ key: "bot", text: "Set up your AI assistant — it'll start answering customers for you.", href: SETUP_HREF, cta: "Set up", tone: "setup" });
    }
    if (bot && ownsWhatsapp && notConnected)
      todos.push({ key: "wa", text: "Connect your WhatsApp number so SmartSeller can answer customers live.", href: connectOrSetupHref(botId), cta: "Connect", tone: "golive" });
    if (commerceOwned && (stats?.products ?? 0) === 0)
      todos.push({ key: "products", text: "Add your products so SmartSeller can sell them for you.", href: "/products", cta: "Add", tone: "setup" });
    if (ownsWebsite && site && !site.published)
      todos.push({ key: "site", text: site.exists ? "Publish your website to start getting found on Google." : "Build your website — live in minutes.", href: "/website", cta: site.exists ? "Publish" : "Build", tone: "golive" });
    if (ownsReviews && !repConnected)
      todos.push({ key: "reviews", text: "Connect your Google review link so customers can review you on Google.", href: "/reviews/settings", cta: "Connect", tone: "golive" });
  }

  const startToday = new Date();
  startToday.setHours(0, 0, 0, 0);
  const startTodayMs = startToday.getTime();
  const startYestMs = startTodayMs - 86400000;
  const orderMs = (o: Order) => new Date(o.created_at).getTime();
  const paid = (o: Order) => o.payment_status === "paid";
  const sumPaid = (list: Order[]) => list.filter(paid).reduce((s, o) => s + (o.amount || 0), 0);
  const yesterdayOrders = orders.filter((o) => orderMs(o) >= startYestMs && orderMs(o) < startTodayMs);
  const todayOrders = orders.filter((o) => orderMs(o) >= startTodayMs);
  const rupees = (paise: number) => `₹${Math.round(paise / 100).toLocaleString("en-IN")}`;

  const staleMs = Date.now() - 30 * 86400000;
  const winBack = customers.filter((c) => c.orders > 0 && c.last_activity && new Date(c.last_activity).getTime() < staleMs).length;
  if (loaded && winBack > 0)
    todos.push({ key: "winback", text: `${winBack} ${winBack === 1 ? "customer hasn't" : "customers haven't"} bought in 30 days — win them back.`, href: "/customers?segment=winback", cta: "View", tone: "golive" });

  const toneOrder = { urgent: 0, golive: 1, setup: 2 } as const;
  todos.sort((a, b) => toneOrder[a.tone] - toneOrder[b.tone]);

  // Customers waiting for a reply get their own row (replyWaiting below) and `winback`
  // belongs to the Brain; "Needs you now" lists the rest as nudges.
  const actionTodos = todos.filter((t) => t.key !== "winback");
  const visibleTodos = showAllTodos ? actionTodos : actionTodos.slice(0, 5);

  const pendingOrders = orders.filter((o) => o.status === "pending").length;
  // Open WhatsApp order/booking events the bot flagged live in Leads, not the orders
  // table — count them too so the card never says "all confirmed" while one waits.
  const waOpenOrders = stats?.open_whatsapp_orders ?? 0;
  const pendingTotal = pendingOrders + waOpenOrders;
  const pendingHref = waOpenOrders && !pendingOrders && botId ? `/bots/${botId}/orders` : "/orders";
  // The two live counts lead "Needs you now". The WhatsApp count comes from stats, so it
  // shows even while the order list is loading or has failed. "All caught up" needs both
  // counts at zero, no nudge left, AND the order list loaded: until then a pending order
  // may be hiding.
  const replyWaiting = loaded && !!botId && needsReply > 0;
  const ordersWaiting = loaded && pendingTotal > 0;
  const ordersKnown = !ordersLoading && !todayErr;
  const caughtUp = !replyWaiting && !ordersWaiting && actionTodos.length === 0;
  const briefMayReassure = ordersKnown && !replyWaiting && !ordersWaiting;

  // Process the once-only celebrations. PRIMARY = the server `celebrate[]` (fires only
  // for milestones the backend actually recorded, so a PRE-EXISTING order never triggers
  // a false "first order", and ack() stops per-browser re-fires). FALLBACK (only when the
  // activation endpoint errored) = the localStorage guard for first_order.
  const fireFirstOrder = () => {
    const first = [...orders].sort((a, b) => orderMs(a) - orderMs(b))[0];
    setFirstOrder({ amount: first.amount, name: first.customer_name || "a customer" });
    setConfetti(true);
  };
  useEffect(() => {
    if (!activationLoaded) return;
    // Moment A follow-up — the store went live (published elsewhere / not yet acked here).
    if (!firedRef.current.has("published") && celebrate.includes("published") && site) {
      firedRef.current.add("published");
      setGoLiveBanner({ business: site.config.business.name || businessName || "Your store", slug: site.slug });
      setConfetti(true);
      api.ackActivation("published").catch(() => {});
    }
    // Moment B — the workspace's first-ever order (needs the order list for the amount).
    if (!firedRef.current.has("first_order") && !ordersLoading && orders.length > 0) {
      if (celebrate.includes("first_order")) {
        firedRef.current.add("first_order");
        fireFirstOrder();
        api.ackActivation("first_order").catch(() => {});
      } else if (activationErr && wsId && shouldCelebrate("first_order", wsId)) {
        firedRef.current.add("first_order");
        markCelebrated("first_order", wsId);
        fireFirstOrder();
      }
    }
  }, [activationLoaded, activationErr, celebrate, ordersLoading, orders.length, site, wsId, businessName]); // eslint-disable-line react-hooks/exhaustive-deps

  // ── Recent activity — interleave orders + conversations, newest first, max 6.
  type Activity = { key: string; kind: "order" | "chat"; title: string; sub?: string; at: number; href: string; alert?: boolean };
  const activities: Activity[] = [];
  orders
    .slice()
    .sort((a, b) => orderMs(b) - orderMs(a))
    .slice(0, 5)
    .forEach((o) => activities.push({
      key: `o-${o.id}`,
      kind: "order",
      title: `${o.kind === "booking" ? "Booking" : "Order"} — ${rupees(o.amount)}`,
      sub: `${o.customer_name || "Customer"} · ${o.status}`,
      at: orderMs(o),
      href: "/orders",
    }));
  (stats?.recent ?? []).slice(0, 5).forEach((c) => activities.push({
    key: `c-${c.bot_id}-${c.wa_id}`,
    kind: "chat",
    title: contactShortLabel(c.wa_id, c.name),
    sub: c.last_message,
    at: new Date(c.last_at).getTime(),
    href: `/bots/${c.bot_id}/chats`,
    alert: c.needs_attention,
  }));
  activities.sort((a, b) => b.at - a.at);
  const feed = activities.slice(0, 6);
  const feedLoading = ordersLoading && stats === null && !todayErr;

  // ── Activation checklist steps — composed from OWNED channels, aimed at the
  //    first order (or first review, when reviews is the only channel). ──────────
  const productsDone = (stats?.products ?? 0) > 0;
  const waDone = !!bot && !notConnected;
  const hasOrders = orders.length > 0;
  const siteExists = !!site?.exists;
  const sitePublished = !!site?.published;
  const terminalDone = commerceOwned ? hasOrders : repHasReview;

  const connectHref = connectOrSetupHref(botId);

  const storeStep: ActStep = {
    key: "store",
    title: siteExists ? "Your store is ready" : "Create your online store",
    done: siteExists,
    cta: siteExists ? { label: "Preview & edit", href: "/website" } : { label: "Build it", href: "/website/new" },
  };
  const assistantStep: ActStep = {
    key: "assistant",
    title: bot ? "Your AI assistant is ready" : "Set up your AI assistant",
    done: !!bot,
    cta: !bot ? { label: "Set up", href: SETUP_HREF } : undefined,
  };
  const productsStep: ActStep = {
    key: "products",
    title: productsDone ? "Products added" : "Add your products",
    done: productsDone,
    cta: !productsDone ? { label: "Add products", href: "/products" } : undefined,
  };
  const connectWaStep: ActStep = {
    key: "connect_wa",
    title: waDone ? "WhatsApp connected" : "Connect your WhatsApp number",
    done: waDone,
    cta: !waDone ? { label: "Connect", href: connectHref } : undefined,
  };
  // WhatsApp-only journey: set up → products → test chat → go live → connect → broadcast.
  const testedDone = testedChat || hasOrders;
  const testChatStep: ActStep = {
    key: "test_chat",
    title: testedDone ? "You tried your bot in Test chat" : "Try your bot in Test chat",
    done: testedDone,
    cta: !testedDone ? { label: "Open Test chat", href: botId ? `${botHref(botId)}/test` : SETUP_HREF } : undefined,
  };
  const goLiveWaStep: ActStep = {
    key: "go_live",
    title: waPaid ? "Your WhatsApp AI is live" : "Go live — turn on real WhatsApp replies",
    done: waPaid,
    cta: !waPaid ? { label: "Go live", href: "/billing" } : undefined,
  };
  const connectWaShareStep: ActStep = {
    ...connectWaStep,
    node: waDone && waLink && !hasOrders ? <ShareRow link={waLink} shareText="Chat with us on WhatsApp:" /> : undefined,
  };
  const broadcastStep: ActStep = {
    key: "broadcast",
    title: hasBroadcast ? "First broadcast sent" : "Send your first broadcast",
    done: hasBroadcast,
    cta: !hasBroadcast ? { label: "Create broadcast", href: "/broadcasts/campaigns" } : undefined,
  };
  const whatsappSteps: ActStep[] = [assistantStep, productsStep, testChatStep, goLiveWaStep, connectWaShareStep, broadcastStep];

  // Terminal step — website flavour (build → publish → share → first order).
  const websiteLiveStep: ActStep = hasOrders
    ? { key: "live", title: "You got your first order 🎉", done: true, cta: { label: "View orders", href: "/orders" } }
    : sitePublished
      ? { key: "live", title: "Share your store & get your first order", done: false, node: <ShareRow link={websiteLink} /> }
      : siteExists
        ? {
            key: "live",
            title: "Go live & get your first order",
            done: false,
            cta: { label: "Go live", onClick: () => setShowPublish(true) },
            node: <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>No payment setup needed to launch — start with Cash-on-Delivery.</p>,
          }
        : { key: "live", title: "Go live & get your first order", done: false, cta: { label: "Build your store", href: "/website/new" } };

  // Reviews steps — only surface as the checklist when reviews is the sole channel.
  const reviewsSteps: ActStep[] = [
    {
      key: "reviews_connect",
      title: repConnected ? "Google review link connected" : "Connect your Google review link",
      done: repConnected,
      cta: !repConnected ? { label: "Connect", href: "/reviews/settings" } : undefined,
    },
    {
      key: "reviews_qr",
      title: repHasReview ? "Your first review is in 🎉" : "Put your review QR to work",
      done: repHasReview,
      cta: !repHasReview ? { label: "Get the QR", href: "/reviews" } : undefined,
    },
  ];

  const whatsappOnly = ownsWhatsapp && !ownsWebsite;
  const actSteps: ActStep[] = [];
  if (whatsappOnly) {
    actSteps.push(...whatsappSteps);
  } else if (commerceOwned) {
    actSteps.push(storeStep);
    if (ownsWhatsapp) actSteps.push(assistantStep);
    actSteps.push(productsStep); // shared by both commerce channels — appears once
    if (ownsWhatsapp) actSteps.push(connectWaStep);
    actSteps.push(websiteLiveStep);
  } else if (ownsReviews) {
    actSteps.push(...reviewsSteps);
  }

  const actDone = actSteps.filter((s) => s.done).length;
  const showChecklist = loaded && actDone < actSteps.length;

  const allDone = whatsappOnly ? actDone === actSteps.length : terminalDone;
  const checklistTitle = allDone
    ? "You're all set"
    : whatsappOnly
      ? "Get your WhatsApp AI live"
      : commerceOwned
        ? "Get your first order"
        : "Get your first review";
  const checklistSubtitle = allDone
    ? (whatsappOnly
        ? "Nicely done — SmartSeller is answering your customers on WhatsApp."
        : commerceOwned ? "Nicely done — SmartSeller is running your store." : "Nicely done — your Google rating is growing.")
    : (whatsappOnly
        ? "A few quick steps until SmartSeller answers your customers 24/7."
        : commerceOwned ? "A few quick steps to your first sale." : "A few quick steps to your first review.");

  // "After your first order" — composed by entitlement (website polish + a reviews
  // nudge for commerce workspaces that also own reviews).
  const deferred: { label: string; href: string }[] = [];
  if (ownsWebsite) {
    deferred.push(
      { label: "Add a custom domain", href: "/website" },
      { label: "Improve your Google SEO", href: "/website/editor" },
      { label: "Set up delivery & shipping", href: "/website/editor" },
    );
  }
  if (ownsReviews && commerceOwned) {
    deferred.push({ label: "Set up Google reviews — QR + Google link", href: "/reviews/settings" });
  }

  // Brand-new workspace (no bot, no products, no site): the checklist IS the dashboard.
  const isNewWorkspace = loaded && !bot && (stats?.products ?? 0) === 0 && !site?.exists;

  // ── Dashboard-side publish (checklist "Go live") — reuses PublishModal. ──
  // The backend emits `published` in publishWebsite; we celebrate optimistically at the
  // moment and ack it so the server signal (and any other tab) won't replay it.
  const doDashPublish = async (slug: string) => {
    const firstGoLive = !!site && !site.published;
    await api.publishWebsite(slug);
    const s = await api.getWebsite();
    setSite(s);
    setShowPublish(false);
    if (firstGoLive && !firedRef.current.has("published")) {
      firedRef.current.add("published");
      setGoLiveBanner({ business: s.config.business.name || "Your store", slug: s.slug });
      setConfetti(true);
      api.ackActivation("published").catch(() => {});
    }
  };
  const doDashUnpublish = async () => {
    await api.unpublishWebsite();
    const s = await api.getWebsite().catch(() => site);
    setSite(s);
    setShowPublish(false);
  };
  const dismissGoLive = () => setGoLiveBanner(null);

  const hasShare = !!(websiteLink || waLink || chatLink);
  const shareButtons = hasShare && (
    <>
      <span className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Share</span>
      {websiteLink && (
        <ShareButton
          label="website link"
          copied={copiedKey === "site"}
          onClick={() => copyLink("site", websiteLink)}
          icon={
            <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M21 12a9 9 0 01-9 9m9-9a9 9 0 00-9-9m9 9H3m9 9a9 9 0 01-9-9m9 9c1.657 0 3-4.03 3-9s-1.343-9-3-9m0 18c-1.657 0-3-4.03-3-9s1.343-9 3-9m-9 9a9 9 0 019-9" />
            </svg>
          }
        />
      )}
      {waLink && (
        <ShareButton
          label="WhatsApp link"
          copied={copiedKey === "wa"}
          onClick={() => copyLink("wa", waLink)}
          icon={
            <svg className="w-4 h-4" fill="currentColor" viewBox="0 0 24 24">
              <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884" />
            </svg>
          }
        />
      )}
      {chatLink && (
        <ShareButton
          label="chat link"
          copied={copiedKey === "chat"}
          onClick={() => copyLink("chat", chatLink)}
          icon={
            <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
            </svg>
          }
        />
      )}
    </>
  );

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto space-y-5 sm:space-y-6 animate-fade-up">

      {/* Celebration confetti (dep-free, reduced-motion-aware). */}
      <Celebrate fire={confetti} onDone={() => setConfetti(false)} />

      {/* Moment B — first-order banner (the retention milestone). */}
      {firstOrder && (
        <div className="flex flex-col gap-3 rounded-2xl p-4 sm:flex-row sm:items-center sm:justify-between animate-fade-up" style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--brand)" }}>
          <div className="min-w-0">
            <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>🎉 Your first order! {rupees(firstOrder.amount)} from {firstOrder.name}</h2>
            <p className="mt-0.5 text-xs" style={{ color: "var(--text-secondary)" }}>This is the big one. Reply fast to lock the sale — SmartSeller has the details ready.</p>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            <Link href="/orders" className="rounded-lg px-3.5 py-2 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>Reply on WhatsApp</Link>
            <button onClick={() => setFirstOrder(null)} aria-label="Dismiss" className="grid h-11 w-11 place-items-center rounded-lg text-lg leading-none" style={{ color: "var(--text-muted)" }}>✕</button>
          </div>
        </div>
      )}

      {/* Moment A follow-up — one-time "you're live" banner. */}
      {goLiveBanner && (
        <div className="flex flex-col gap-2 rounded-2xl p-4 sm:flex-row sm:items-center sm:justify-between animate-fade-up" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--emerald)" }}>
          <div className="min-w-0">
            <h2 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>🎉 {goLiveBanner.business} is live!</h2>
            <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>Share your store link everywhere — every visit is a chance at a sale. Taking Cash-on-Delivery orders now.</p>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            {goLiveBanner.slug && <a href={storeUrl(goLiveBanner.slug)} target="_blank" rel="noreferrer" className="rounded-lg px-3.5 py-2 text-sm font-semibold text-white" style={{ backgroundColor: "var(--emerald)" }}>View site ↗</a>}
            <button onClick={dismissGoLive} aria-label="Dismiss" className="grid h-11 w-11 place-items-center rounded-lg text-lg leading-none" style={{ color: "var(--text-muted)" }}>✕</button>
          </div>
        </div>
      )}

      {/* Header — business name + date; Share row joins it on desktop */}
      <div className="flex items-start justify-between gap-4">
        <div>
          <h1 className="text-xl font-bold" style={{ color: "var(--text-primary)" }}>
            {/* Name only once the workspace answered, so the email prefix never flashes first. */}
            Welcome back{wsLoaded ? <>, <span style={{ color: "var(--brand)" }}>{businessName || userName}</span></> : null}
          </h1>
          <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>
            {new Date().toLocaleDateString("en-IN", { weekday: "long", day: "numeric", month: "long" })}
          </p>
          <WatchHowChip step="dashboard" className="mt-2" />
        </div>
        {hasShare && <div className="hidden shrink-0 items-center gap-2 lg:flex">{shareButtons}</div>}
      </div>

      {/* Slim admin banner — only visible to platform admins */}
      {isAdmin && (
        <Link
          href="/admin"
          className="flex items-center justify-between gap-3 rounded-xl px-4 py-2 transition-all hover:opacity-90"
          style={{ backgroundColor: "var(--brand-soft)", border: "1px solid rgba(84, 72, 217,0.25)" }}
        >
          <span className="flex items-center gap-2 text-xs font-semibold" style={{ color: "var(--brand)" }}>
            <svg className="w-4 h-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z" />
            </svg>
            Platform Admin
          </span>
          <span className="shrink-0 text-xs font-medium" style={{ color: "var(--brand)" }}>Open →</span>
        </Link>
      )}

      {isNewWorkspace ? (
        /* Brand-new workspace: the checklist IS the dashboard */
        <>
          <ActivationChecklist steps={actSteps} deferred={deferred} title={checklistTitle} subtitle={checklistSubtitle} />
          <DailyBrief reassure={briefMayReassure} />
        </>
      ) : (
        <>
          {/* Today's Pulse */}
          <div className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4">
            <PulseTile
              label="Revenue today"
              value={ordersLoading ? "—" : rupees(sumPaid(todayOrders))}
              sub={ordersLoading ? undefined : `Yesterday ${rupees(sumPaid(yesterdayOrders))}`}
              href="/orders"
            />
            <PulseTile
              label="Orders today"
              value={ordersLoading ? "—" : String(todayOrders.length)}
              sub={ordersLoading ? undefined : `Yesterday ${yesterdayOrders.length}`}
              href="/orders"
            />
            <PulseTile
              label="Needs reply"
              value={stats ? String(needsReply) : "—"}
              sub={stats ? (needsReply ? "customers waiting" : "all clear") : undefined}
              href={botId ? `/bots/${botId}/chats?needs=1` : undefined}
              accent={needsReply > 0}
            />
            <PulseTile
              label="Pending orders"
              value={ordersLoading ? "—" : String(pendingTotal)}
              sub={ordersLoading ? undefined : (
                waOpenOrders
                  ? `${waOpenOrders} from WhatsApp to confirm`
                  : pendingOrders ? "awaiting confirmation" : "all confirmed"
              )}
              href={pendingHref}
            />
          </div>

          {todayErr && (
            <Alert variant="error" title="Couldn't load today's numbers." action={{ label: "Try again", onClick: loadToday }}>
              Check your internet and try again.
            </Alert>
          )}

          {/* Needs you now + Recent activity (left) · DailyBrief + Get set up (right).
              Mobile: wrappers dissolve (contents) and order-* interleaves the four cards. */}
          <div className="flex flex-col gap-5 sm:gap-6 lg:grid lg:grid-cols-12 lg:items-start">
            <div className="contents lg:block lg:col-span-7 lg:space-y-6 lg:[&:has(+div:empty)]:col-span-12">

              {/* Needs you now */}
              <div className="order-1 rounded-2xl p-4 sm:p-5 space-y-3" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Needs you now</h2>
                {!loaded ? (
                  todayErr ? (
                    <p className="text-sm" style={{ color: "var(--text-muted)" }}>
                      Your to-dos show here once today&apos;s numbers load.
                    </p>
                  ) : (
                    <div className="space-y-2">
                      <div className="h-12 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
                      <div className="h-12 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
                    </div>
                  )
                ) : caughtUp ? (
                  ordersKnown ? (
                    <Alert variant="success">
                      You&apos;re all caught up. SmartSeller is handling things — check back tomorrow.
                    </Alert>
                  ) : (
                    <p className="text-sm" style={{ color: "var(--text-muted)" }}>
                      Your to-dos show here once today&apos;s numbers load.
                    </p>
                  )
                ) : (
                  <div className="space-y-2">
                    {replyWaiting && (
                      <div
                        className="flex flex-col gap-3 rounded-xl px-4 py-3 sm:flex-row sm:items-center sm:justify-between"
                        style={{ backgroundColor: "var(--bg-hover)", borderLeft: "3px solid var(--warn)" }}
                      >
                        <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>
                          {needsReply} {needsReply === 1 ? "customer is" : "customers are"} waiting for a reply
                        </p>
                        <Link
                          href={`/bots/${botId}/chats?needs=1`}
                          className="inline-flex min-h-11 shrink-0 items-center justify-center rounded-lg px-4 text-sm font-semibold text-white transition-opacity hover:opacity-90"
                          style={{ backgroundColor: "var(--brand)" }}
                        >
                          Open inbox
                        </Link>
                      </div>
                    )}
                    {ordersWaiting && (
                      <Link
                        href={pendingHref}
                        className="flex min-h-11 items-center justify-between gap-3 rounded-xl px-4 py-3 transition-all hover:opacity-90"
                        style={{ backgroundColor: "var(--bg-hover)", borderLeft: "3px solid var(--warn)" }}
                      >
                        <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
                          {pendingTotal} {pendingTotal === 1 ? "order is" : "orders are"} waiting for you to confirm
                        </p>
                        <span className="shrink-0 text-xs font-semibold" style={{ color: "var(--brand)" }}>View orders →</span>
                      </Link>
                    )}
                    {visibleTodos.map((t) => {
                      const color = t.tone === "urgent" ? "#f59e0b" : "var(--brand)";
                      return (
                        <Link
                          key={t.key}
                          href={t.href}
                          className="flex min-h-11 items-center justify-between gap-3 rounded-xl px-4 py-3 transition-all hover:opacity-90 sm:min-h-0"
                          style={{ backgroundColor: "var(--bg-hover)", borderLeft: `3px solid ${color}` }}
                        >
                          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>{t.text}</p>
                          <span className="shrink-0 text-xs font-semibold" style={{ color: "var(--brand)" }}>{t.cta} →</span>
                        </Link>
                      );
                    })}
                    {actionTodos.length > 5 && !showAllTodos && (
                      <button
                        onClick={() => setShowAllTodos(true)}
                        className="min-h-11 px-1 text-xs font-semibold sm:min-h-0"
                        style={{ color: "var(--text-muted)" }}
                      >
                        Show all ({actionTodos.length})
                      </button>
                    )}
                  </div>
                )}
              </div>

              {/* Recent activity */}
              <div className="order-3 rounded-2xl p-4 sm:p-5 space-y-3" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Recent activity</h2>
                {feedLoading ? (
                  <div className="space-y-2">
                    <div className="h-12 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
                    <div className="h-12 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
                    <div className="h-12 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
                  </div>
                ) : feed.length === 0 ? (
                  <p className="text-sm" style={{ color: "var(--text-muted)" }}>
                    {todayErr
                      ? "Recent orders and chats show here once today's numbers load."
                      : "No activity yet today — new orders and chats will show here."}
                  </p>
                ) : (
                  <div className="space-y-2">
                    {feed.map((a) => (
                      <Link
                        key={a.key}
                        href={a.href}
                        className="flex min-h-11 items-center gap-3 rounded-xl px-3 py-2.5 transition-all hover:opacity-90 sm:min-h-0"
                        style={{ backgroundColor: "var(--bg-hover)", borderLeft: `3px solid ${a.alert ? "#f59e0b" : "transparent"}` }}
                      >
                        <span className="shrink-0" style={{ color: "var(--text-muted)" }}>
                          {a.kind === "order" ? (
                            <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                              <path strokeLinecap="round" strokeLinejoin="round" d="M16 11V7a4 4 0 00-8 0v4M5 9h14l1 12H4L5 9z" />
                            </svg>
                          ) : (
                            <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                              <path strokeLinecap="round" strokeLinejoin="round" d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
                            </svg>
                          )}
                        </span>
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-sm" style={{ color: "var(--text-primary)" }}>{a.title}</span>
                          {a.sub && <span className="block truncate text-xs" style={{ color: "var(--text-muted)" }}>{a.sub}</span>}
                        </span>
                        <span className="shrink-0 text-[11px] tabular-nums" style={{ color: "var(--text-muted)" }}>{timeAgo(a.at)}</span>
                      </Link>
                    ))}
                  </div>
                )}
              </div>
            </div>

            {/* Right column: hides itself when both cards are absent; the left column
                detects that via :has() and expands to the full width (no dead gutter). */}
            <div className="contents lg:block lg:col-span-5 lg:space-y-6 lg:empty:hidden [&>*]:order-2">
              <DailyBrief reassure={briefMayReassure} quietHero={replyWaiting} />
              {showChecklist && <ActivationChecklist steps={actSteps} deferred={deferred} title={checklistTitle} subtitle={checklistSubtitle} className="order-4!" />}
            </div>
          </div>

          {/* Share — mobile only (desktop shows it beside the header) */}
          {hasShare && <div className="flex items-center gap-2 lg:hidden">{shareButtons}</div>}
        </>
      )}

      {showPublish && site && <PublishModal site={site} onClose={() => setShowPublish(false)} onPublish={doDashPublish} onUnpublish={doDashUnpublish} />}

    </div>
  );
}
