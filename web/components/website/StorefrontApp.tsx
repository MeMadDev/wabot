"use client";

import { useEffect, useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { api, formatINR, type Breakdown, type Order, type PayIntent, type Product, type ProductRating, type PublicProductPage, type ReputationResponse, type StoreAddress, type StoreCustomer, type WebsiteConfig, type WebsitePage, type WebsiteProductTemplate } from "@/lib/api";
import SiteRenderer, { StorePageContent, renderPageSections, buildSharedSectionProps } from "@/components/website/SiteRenderer";
import ProductDetail from "@/components/website/ProductDetail";
import ProductPage from "@/components/website/ProductPage";
import QtyStepper from "@/components/website/QtyStepper";
import CustomerAccount from "@/components/website/CustomerAccount";
import { stockInfo } from "@/components/website/stock";
import { effectivePrice, effectiveProduct } from "@/components/website/variants";

// StoreRoute selects which page StorefrontApp renders. All routes share ONE client
// instance so cart/checkout/account state + overlays persist (cart also survives a real
// navigation via per-slug localStorage). "home" = today's storefront; "product" + "page"
// are the S9 SSR routes, seeded with server-fetched data (0 client refetch).
export type StoreRoute =
  | { kind: "home" }
  | { kind: "product"; handle: string; data: PublicProductPage }
  | { kind: "page"; handle: string; page: WebsitePage };

// StorefrontApp wraps the presentational SiteRenderer with the live commerce
// flow: product modal → cart → checkout → sandbox payment → confirmation. Cart
// state lives client-side; the order AMOUNT is computed server-side at checkout
// (never trusted from here).

type CartLine = { product: Product; qty: number; variant?: string };
type View = "store" | "checkout" | "pay" | "done";

// A cart line is identified by product + chosen option, so the same product in two
// sizes is two lines.
const lineKey = (l: { product: Product; variant?: string }) => `${l.product.id}::${l.variant ?? ""}`;

// Structured delivery address. Stored/sent as one composed string (the backend
// keeps a single address field), but collected as proper fields with a free
// India-Post pincode lookup that fills city + state.
type Addr = { line1: string; area: string; city: string; state: string; pincode: string };
const emptyAddr: Addr = { line1: "", area: "", city: "", state: "", pincode: "" };
function composeAddr(a: Addr): string {
  const tail = [a.city, a.state].map((s) => s.trim()).filter(Boolean).join(", ");
  const region = [tail, a.pincode.trim()].filter(Boolean).join(" - ");
  return [a.line1, a.area, region].map((s) => s.trim()).filter(Boolean).join(", ");
}

// Razorpay Checkout types (the script attaches window.Razorpay at runtime).
type RazorpayResult = { razorpay_payment_id: string; razorpay_order_id: string; razorpay_signature: string };
type RazorpayOptions = {
  key?: string; order_id?: string; amount: number; currency: string; name: string; description: string;
  prefill?: { name?: string; contact?: string }; theme?: { color?: string };
  handler: (r: RazorpayResult) => void; modal?: { ondismiss?: () => void };
};
// loadRazorpay injects Checkout.js once and resolves when it's ready.
function loadRazorpay(): Promise<void> {
  return new Promise((resolve) => {
    if (typeof window === "undefined") return resolve();
    if ((window as unknown as { Razorpay?: unknown }).Razorpay) return resolve();
    const existing = document.getElementById("razorpay-checkout-js");
    if (existing) { existing.addEventListener("load", () => resolve(), { once: true }); return; }
    const s = document.createElement("script");
    s.id = "razorpay-checkout-js";
    s.src = "https://checkout.razorpay.com/v1/checkout.js";
    s.onload = () => resolve();
    s.onerror = () => resolve();
    document.body.appendChild(s);
  });
}

// client-side paise for display previews only (server recomputes authoritatively).
function priceToPaise(s?: string): number {
  if (!s) return 0;
  const m = s.replace(/,/g, "").match(/[0-9]+(\.[0-9]{1,2})?/);
  return m ? Math.round(parseFloat(m[0]) * 100) : 0;
}

// relatedTo picks up to 4 "you may also like" products for the open product:
// same category first, then any others to fill the row (never the product itself).
function relatedTo(p: Product, all: Product[]): Product[] {
  const others = all.filter((x) => x.id !== p.id);
  const cat = (p.category || "").trim();
  const sameCat = cat ? others.filter((x) => (x.category || "").trim() === cat) : [];
  const rest = others.filter((x) => !sameCat.includes(x));
  return [...sameCat, ...rest].slice(0, 4);
}

export default function StorefrontApp({
  slug,
  config,
  products,
  ratings,
  categoryOrder,
  testimonials,
  reviewsSummary,
  razorpaySecure,
  preview = false,
  route = { kind: "home" },
  basePath = "",
  productTemplate,
}: {
  slug: string;
  config: WebsiteConfig;
  products: Product[];
  ratings?: Record<string, ProductRating>;
  categoryOrder?: string[];
  testimonials?: ReputationResponse[];
  reviewsSummary?: { avg: number; count: number } | null; // honest google-reviews summary
  razorpaySecure?: boolean; // trust-strip razorpay_secure badge gate
  // preview = true on the in-app Preview tab: the full shopping experience works
  // (modal, cart, checkout, pay) but is SIMULATED — no real order is placed (the
  // site may be an unpublished draft with no slug). The published store uses the
  // real APIs (preview = false).
  preview?: boolean;
  // S9 multi-page: which page to render (default home = today), the store base path
  // ("" on the subdomain / "/storefront/<slug>" in dev — for product/page links), and the
  // resolved product-page template (for /p/<handle> + its appended sections).
  route?: StoreRoute;
  basePath?: string;
  productTemplate?: WebsiteProductTemplate;
}) {
  const router = useRouter();
  // Landing mode (config.kind === "landing"): a no-commerce one-page site. We pass NO
  // cart/account handlers (so the header cart/login buttons vanish), keep product cards
  // inert, short-circuit any product route home (a landing site has no cart route), and
  // never mount the cart/checkout/account overlays. The floating WhatsApp button (theme-
  // driven, in StoreChrome) stays — it's the conversion path. When kind is absent/"" this
  // is `false` and every store render below is byte-identical to today.
  const landing = config.kind === "landing";
  const primary = config.theme?.primary || "#b45309";
  // Local product copy so inline edits (preview/owner) reflect immediately.
  const [prods, setProds] = useState<Product[]>(products);
  useEffect(() => setProds(products), [products]);
  const [cart, setCart] = useState<CartLine[]>([]);
  const [modal, setModal] = useState<Product | null>(null);
  const [cartOpen, setCartOpen] = useState(false);
  const [view, setView] = useState<View>("store");

  // Save an inline product edit (Preview/owner) to the shared catalogue.
  const saveProduct = async (p: Product) => {
    const saved = await api.saveCatalogueProduct(p);
    setProds((list) => list.map((x) => (x.id === saved.id ? saved : x)));
    setModal((m) => (m && m.id === saved.id ? saved : m));
  };

  // checkout / order state
  const [form, setForm] = useState({ name: "", phone: "", address: "", note: "" });
  const [addr, setAddr] = useState<Addr>(emptyAddr); // structured delivery address
  const [orderRef, setOrderRef] = useState("");
  const [orderAmount, setOrderAmount] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [payFailed, setPayFailed] = useState(false);

  // commerce: coupon entry + the server-computed total breakdown (Tier 2).
  const [couponInput, setCouponInput] = useState("");
  const [coupon, setCoupon] = useState(""); // the applied code (sent to the server)
  const [quote, setQuote] = useState<Breakdown | null>(null);
  const cartHasItems = cart.length > 0;

  // customer account state (per-store; only on the live store, not the preview).
  const [custToken, setCustToken] = useState<string | null>(null);
  const [customer, setCustomer] = useState<StoreCustomer | null>(null);
  const [addresses, setAddresses] = useState<StoreAddress[]>([]);
  const [myOrders, setMyOrders] = useState<Order[]>([]);
  const [accountOpen, setAccountOpen] = useState(false);
  const tokenKey = `od-cust-${slug}`;

  const refreshAccount = async (tok: string) => {
    try {
      const acc = await api.storefrontAccount(slug, tok);
      setCustomer(acc.customer);
      setAddresses(acc.addresses ?? []);
      setMyOrders(acc.orders ?? []);
      // Prefill checkout from the saved profile + default address.
      setForm((f) => ({
        ...f,
        name: f.name || acc.customer.name || "",
        phone: f.phone || acc.customer.phone || "",
        address: f.address || acc.addresses?.[0]?.address || "",
      }));
    } catch {
      // token invalid/expired → clear it.
      setCustToken(null);
      setCustomer(null);
      try { localStorage.removeItem(tokenKey); } catch {}
    }
  };

  useEffect(() => {
    if (preview) return;
    let tok: string | null = null;
    try { tok = localStorage.getItem(tokenKey); } catch {}
    if (tok) { setCustToken(tok); refreshAccount(tok); }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const onAuthed = (tok: string, c: StoreCustomer) => {
    setCustToken(tok);
    setCustomer(c);
    try { localStorage.setItem(tokenKey, tok); } catch {}
    setForm((f) => ({ ...f, name: f.name || c.name || "", phone: f.phone || c.phone || "" }));
    refreshAccount(tok);
  };
  const onLogout = () => {
    setCustToken(null);
    setCustomer(null);
    setAddresses([]);
    setMyOrders([]);
    try { localStorage.removeItem(tokenKey); } catch {}
    setAccountOpen(false);
  };

  const cartKey = preview ? "od-cart-preview" : `od-cart-${slug}`;
  useEffect(() => {
    try {
      const raw = localStorage.getItem(cartKey);
      if (raw) setCart(JSON.parse(raw));
    } catch {}
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  useEffect(() => {
    try { localStorage.setItem(cartKey, JSON.stringify(cart)); } catch {}
  }, [cart, cartKey]);

  const cartCount = cart.reduce((n, l) => n + l.qty, 0);
  const subtotal = useMemo(() => cart.reduce((s, l) => s + priceToPaise(effectivePrice(l.product, l.variant)) * l.qty, 0), [cart]);
  const hasBooking = cart.some((l) => l.product.kind === "service");
  // The address actually submitted: structured (delivery) or the free-text field (booking).
  const shippingAddress = hasBooking ? form.address : composeAddr(addr);
  const deliveryReady = hasBooking || (!!addr.line1.trim() && /^\d{6}$/.test(addr.pincode) && !!addr.city.trim());

  // Fetch the authoritative total (delivery/tax/coupon) whenever the checkout is
  // open and the cart or applied coupon changes. The server is the source of truth;
  // we only display this. Clears when the cart empties or we leave checkout.
  useEffect(() => {
    if (view !== "checkout" || !cartHasItems) { setQuote(null); return; }
    let cancelled = false;
    const items = cart.map((l) => ({ product_id: l.product.id!, qty: l.qty, variant: l.variant }));
    const p = preview ? api.previewQuote({ items, coupon }) : api.quote(slug, { items, coupon });
    p.then((b) => { if (!cancelled) setQuote(b); }).catch(() => { if (!cancelled) setQuote(null); });
    return () => { cancelled = true; };
  }, [view, cart, coupon, preview, slug, cartHasItems]);

  const total = quote ? quote.total : subtotal; // what the customer pays

  const addToCart = (p: Product, qty = 1, variant?: string) => {
    const st = stockInfo(effectiveProduct(p, variant)); // stock for the chosen option
    if (st.soldOut) return; // defensive: the buy UI is hidden, but never add a sold-out item
    const key = lineKey({ product: p, variant });
    setCart((c) => {
      const i = c.findIndex((l) => lineKey(l) === key);
      // Cap the line quantity at available stock when inventory is tracked.
      const clamp = (n: number) => (st.tracked ? Math.min(n, st.count) : n);
      if (i >= 0) {
        const next = [...c];
        next[i] = { ...next[i], qty: clamp(next[i].qty + qty) };
        return next;
      }
      return [...c, { product: p, qty: clamp(qty), variant }];
    });
  };
  const setQty = (key: string, qty: number) =>
    setCart((c) => c.flatMap((l) => (lineKey(l) === key ? (qty <= 0 ? [] : [{ ...l, qty }]) : [l])));

  const placeOrder = async () => {
    setBusy(true);
    setError(null);
    try {
      if (preview) {
        // Create a real (tagged) order in the owner's workspace so it shows in
        // the Orders inbox — no published slug needed.
        const res = await api.previewOrder({
          items: cart.map((l) => ({ product_id: l.product.id!, qty: l.qty, variant: l.variant })),
          customer: { name: form.name, phone: form.phone, address: shippingAddress },
          note: form.note,
          coupon,
        });
        setOrderRef(res.ref);
        setOrderAmount(res.amount);
        setView("pay");
        setPayFailed(false);
        return;
      }
      const res = await api.createOrder(slug, {
        items: cart.map((l) => ({ product_id: l.product.id!, qty: l.qty, variant: l.variant })),
        customer: { name: form.name, phone: form.phone, address: shippingAddress },
        note: form.note,
        coupon,
      }, custToken ?? undefined);
      setOrderRef(res.ref);
      setOrderAmount(res.amount);
      setPayFailed(false);
      // Start the payment intent; if this store uses a real gateway (Razorpay),
      // open its Checkout. Otherwise show the sandbox pay screen.
      const intent = await api.startPayment(slug, res.ref);
      if (intent.provider === "razorpay") {
        await openRazorpay(intent, res.ref);
      } else {
        setView("pay");
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  // openRazorpay loads Razorpay Checkout and runs it for this order; on success we
  // confirm server-side (signature verified) and finish.
  const openRazorpay = async (intent: PayIntent, ref: string) => {
    await loadRazorpay();
    const p = (intent.params ?? {}) as { key_id?: string; razorpay_order_id?: string };
    const Razorpay = (window as unknown as { Razorpay: new (o: RazorpayOptions) => { open: () => void } }).Razorpay;
    if (!Razorpay || !p.key_id || !p.razorpay_order_id) { setView("pay"); setPayFailed(true); return; }
    const rzp = new Razorpay({
      key: p.key_id,
      order_id: p.razorpay_order_id,
      amount: intent.amount,
      currency: intent.currency,
      name: config.business.name,
      description: `Order ${ref.slice(0, 8)}`,
      prefill: { name: form.name, contact: form.phone },
      theme: { color: primary },
      handler: async (resp: RazorpayResult) => {
        try {
          const r = await api.confirmPayment(slug, ref, {
            razorpay_payment_id: resp.razorpay_payment_id,
            razorpay_order_id: resp.razorpay_order_id,
            razorpay_signature: resp.razorpay_signature,
          });
          if (r.paid) { setCart([]); setView("done"); }
          else { setView("pay"); setPayFailed(true); }
        } catch { setView("pay"); setPayFailed(true); }
      },
      modal: { ondismiss: () => setView("checkout") },
    });
    rzp.open();
  };

  const pay = async (outcome: "success" | "fail") => {
    setBusy(true);
    setError(null);
    try {
      if (preview) {
        const res = await api.previewConfirm(orderRef, outcome);
        if (res.paid) { setCart([]); setView("done"); }
        else setPayFailed(true);
        return;
      }
      const res = await api.confirmPayment(slug, orderRef, { outcome });
      if (res.paid) {
        setCart([]);
        setView("done");
      } else {
        setPayFailed(true);
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="min-h-screen bg-white">
      {preview && (
        <div className="px-4 py-2 text-center text-xs font-medium text-white" style={{ backgroundColor: "#111827" }}>
          {landing
            ? "👁 Preview — this is a landing page. Publish to share it and get enquiries on WhatsApp."
            : "👁 Preview — the full shopping flow works here, but orders are simulated. Publish to take real orders."}
        </div>
      )}
      {(() => {
        // Live store → product cards + gallery navigate to the real /p/<handle> PAGE
        // (crawlable <Link> + router push). Preview → cards open the quick-view MODAL (the
        // product routes aren't served under /website/preview).
        const productHref = (p: Product) => (p.handle ? `${basePath}/p/${p.handle}` : undefined);
        const goToProduct = (p: Product) => { const h = productHref(p); if (h) router.push(h); };
        // On a landing site, drop every commerce handler: no cart button (interactive
        // false), no login, inert product cards. A store keeps today's exact chrome.
        const chrome = {
          interactive: !landing,
          cartCount,
          onCartClick: landing ? undefined : () => setCartOpen(true),
          onAccountClick: preview || landing ? undefined : () => setAccountOpen(true),
          accountName: landing ? "" : customer?.name?.split(" ")[0] || (customer ? "Account" : ""),
        };
        // Shared SectionView props for the product-template appends + extra pages (drawn
        // through the SAME renderer as Home). Cards → Links on the live store; on landing
        // cards are inert with no href (safe — the landing recipe ships no product sections).
        const shared = buildSharedSectionProps(config, prods, {
          interactive: !landing,
          onProductClick: landing ? undefined : preview ? (p: Product) => setModal(p) : goToProduct,
          productHref: landing ? undefined : preview ? undefined : productHref,
          ratings, categoryOrder,
          googleReviews: testimonials, reviewsSummary, razorpaySecure,
          basePath,
        });

        // A landing site has no product route — short-circuit /p/<handle> to the page body
        // (belt-and-suspenders: the backend also blocks commerce endpoints for landing).
        if (route.kind === "product" && !landing) {
          const d = route.data;
          const tmpl = productTemplate ?? {};
          const appended = tmpl.sections && tmpl.sections.length ? renderPageSections(tmpl.sections, shared) : null;
          return (
            <StorePageContent config={config} basePath={basePath} {...chrome}>
              <ProductPage
                product={d.product}
                related={d.related}
                rating={d.rating}
                reviews={d.reviews}
                primary={primary}
                slug={slug}
                basePath={basePath}
                productHref={(p) => productHref(p) ?? `${basePath}/p/${p.handle ?? ""}`}
                waNumber={config.business.whatsapp || config.business.phone}
                businessName={config.business.name}
                template={tmpl}
                appendedSections={appended}
                canReview={!preview}
                onAdd={(qty, variant) => { addToCart(d.product, qty, variant); setCartOpen(true); }}
                onBuyNow={(qty, variant) => { addToCart(d.product, qty, variant); setView("checkout"); }}
              />
            </StorePageContent>
          );
        }
        if (route.kind === "page") {
          return (
            <StorePageContent config={config} basePath={basePath} {...chrome}>
              {renderPageSections(route.page.sections ?? [], shared)}
            </StorePageContent>
          );
        }
        // Home (default = today's storefront, byte-identical when no pages / kind absent).
        // Landing: no cart/account handlers + interactive false ⇒ commerce chrome vanishes.
        return (
          <SiteRenderer
            config={config}
            products={prods}
            interactive={!landing}
            onHome
            basePath={basePath}
            cartCount={cartCount}
            onCartClick={landing ? undefined : () => setCartOpen(true)}
            onProductClick={landing ? undefined : preview ? (p) => setModal(p) : goToProduct}
            productHref={landing ? undefined : preview ? undefined : productHref}
            onAccountClick={landing ? undefined : preview ? undefined : () => setAccountOpen(true)}
            accountName={landing ? "" : customer?.name?.split(" ")[0] || (customer ? "Account" : "")}
            ratings={ratings}
            categoryOrder={categoryOrder}
            googleReviews={testimonials}
            reviewsSummary={reviewsSummary}
            razorpaySecure={razorpaySecure}
          />
        );
      })()}

      {/* Editor / in-app-preview quick-view MODAL — ONLY in preview (the live store opens
          the product PAGE via a real <Link>). Kept byte-identical for the editor preview. */}
      {!landing && preview && modal && (
        <ProductDetail
          product={modal}
          primary={primary}
          editable={preview}
          related={relatedTo(modal, prods)}
          onSelect={(p) => setModal(p)}
          slug={slug}
          canReview={!preview}
          initialRating={ratings?.[String(modal.id)]}
          onClose={() => setModal(null)}
          onAdd={(qty, variant) => { addToCart(modal, qty, variant); setModal(null); setCartOpen(true); }}
          onBuyNow={(qty, variant) => { addToCart(modal, qty, variant); setModal(null); setView("checkout"); }}
          onSave={saveProduct}
        />
      )}

      {/* Cart drawer (never on a landing site — no commerce) */}
      {!landing && cartOpen && view === "store" && (
        <Drawer title="Your cart" onClose={() => setCartOpen(false)}>
          {cart.length === 0 ? (
            <p className="text-sm text-gray-500">Your cart is empty.</p>
          ) : (
            <>
              <div className="space-y-3">
                {cart.map((l) => {
                  const lineSt = stockInfo(effectiveProduct(l.product, l.variant));
                  const each = effectivePrice(l.product, l.variant);
                  return (
                  <div key={lineKey(l)} className="flex items-start gap-3">
                    {l.product.image_url ? (
                      // eslint-disable-next-line @next/next/no-img-element
                      <img src={l.product.image_url} alt={l.product.name} className="h-14 w-14 rounded-lg object-cover" />
                    ) : (
                      <div className="h-14 w-14 rounded-lg bg-gray-100" />
                    )}
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-sm font-semibold text-gray-900">{l.product.name}</div>
                      {l.variant && <div className="text-xs text-gray-400">{l.variant}</div>}
                      <div className="text-xs text-gray-500">{each} each</div>
                      <div className="mt-2">
                        <QtyStepper value={l.qty} onChange={(n) => setQty(lineKey(l), n)} primary={primary} min={0} max={lineSt.tracked ? lineSt.count : undefined} size="sm" />
                      </div>
                    </div>
                    <div className="shrink-0 text-sm font-bold tabular-nums text-gray-900">
                      {formatINR(priceToPaise(each) * l.qty)}
                    </div>
                  </div>
                  );
                })}
              </div>
              <div className="mt-5 flex items-center justify-between border-t pt-4 text-sm font-semibold text-gray-900">
                <span>Subtotal</span>
                <span>{formatINR(subtotal)}</span>
              </div>
              <button
                onClick={() => { setCartOpen(false); setView("checkout"); }}
                className="mt-4 w-full rounded-xl py-3 text-sm font-semibold text-white"
                style={{ backgroundColor: primary }}
              >
                {hasBooking ? "Continue to booking" : "Checkout"}
              </button>
            </>
          )}
        </Drawer>
      )}

      {/* Checkout / Pay / Done overlay (never on a landing site — no checkout) */}
      {!landing && view !== "store" && (
        <Overlay onClose={view === "done" ? () => setView("store") : undefined}>
          {view === "checkout" && (
            <div className="space-y-4">
              <h2 className="text-lg font-bold text-gray-900">{hasBooking ? "Your booking details" : "Delivery details"}</h2>
              {!preview && !customer && (
                <button
                  onClick={() => { setView("store"); setAccountOpen(true); }}
                  className="w-full rounded-lg border py-2 text-xs font-medium"
                  style={{ borderColor: primary, color: primary }}
                >
                  Log in for faster checkout — or continue as guest
                </button>
              )}
              {!preview && customer && addresses.length > 0 && (
                <select
                  className={inp}
                  onChange={(e) => { if (e.target.value) { hasBooking ? setForm({ ...form, address: e.target.value }) : setAddr({ ...emptyAddr, line1: e.target.value }); } }}
                  defaultValue=""
                >
                  <option value="">Use a saved address…</option>
                  {addresses.map((a) => <option key={a.id} value={a.address}>{a.address}</option>)}
                </select>
              )}
              {error && <p className="text-sm text-red-500">{error}</p>}
              <Field label="Full name *"><input className={inp} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></Field>
              <Field label="WhatsApp number *"><input className={inp} placeholder="+91…" value={form.phone} onChange={(e) => setForm({ ...form, phone: e.target.value })} /></Field>
              {hasBooking ? (
                <Field label="Address (optional)"><textarea rows={2} className={inp} value={form.address} onChange={(e) => setForm({ ...form, address: e.target.value })} /></Field>
              ) : (
                <AddressFields value={addr} onChange={setAddr} />
              )}
              {hasBooking && (
                <Field label="Preferred date / time & notes"><textarea rows={2} className={inp} placeholder="e.g. Sat 5pm, bridal trial" value={form.note} onChange={(e) => setForm({ ...form, note: e.target.value })} /></Field>
              )}
              {/* Coupon code */}
              <div className="border-t pt-4">
                <div className="flex gap-2">
                  <input
                    className={inp}
                    placeholder="Discount code"
                    value={couponInput}
                    onChange={(e) => setCouponInput(e.target.value.toUpperCase())}
                    onKeyDown={(e) => { if (e.key === "Enter") setCoupon(couponInput.trim()); }}
                  />
                  {coupon && quote?.coupon_code ? (
                    <button onClick={() => { setCoupon(""); setCouponInput(""); }} className="shrink-0 rounded-xl border px-4 text-sm font-medium text-gray-600">Remove</button>
                  ) : (
                    <button onClick={() => setCoupon(couponInput.trim())} disabled={!couponInput.trim()} className="shrink-0 rounded-xl px-4 text-sm font-semibold text-white disabled:opacity-40" style={{ backgroundColor: primary }}>Apply</button>
                  )}
                </div>
                {quote?.coupon_error && <p className="mt-1.5 text-xs text-red-500">{quote.coupon_error}</p>}
                {quote?.coupon_code && <p className="mt-1.5 text-xs font-medium text-emerald-600">Code {quote.coupon_code} applied ✓</p>}
              </div>

              {/* Order summary (server-computed) */}
              <div className="space-y-1.5 border-t pt-4 text-sm text-gray-600">
                <Row label="Subtotal" value={formatINR(quote ? quote.subtotal : subtotal)} />
                {!!quote?.discount && <Row label="Discount" value={`− ${formatINR(quote.discount)}`} accent="#059669" />}
                {!!quote?.delivery_fee && <Row label="Delivery" value={formatINR(quote.delivery_fee)} />}
                {!!quote && quote.delivery_fee === 0 && !hasBooking && !!config.commerce?.delivery_fee && <Row label="Delivery" value="FREE" accent="#059669" />}
                {!!quote?.tax && <Row label={quote.tax_label || "Tax"} value={formatINR(quote.tax)} />}
                <div className="flex items-center justify-between border-t pt-2 text-base font-bold text-gray-900">
                  <span>Total</span><span>{formatINR(total)}</span>
                </div>
              </div>
              {quote?.below_min && (
                <p className="text-xs font-medium text-red-500">
                  Minimum order is {formatINR(quote.min_order || 0)}. Add more items to continue.
                </p>
              )}
              <div className="flex gap-2">
                <button onClick={() => setView("store")} className="rounded-xl border px-4 py-3 text-sm font-medium text-gray-600">Back</button>
                <button
                  onClick={placeOrder}
                  disabled={busy || !form.name.trim() || !form.phone.trim() || !deliveryReady || quote?.below_min}
                  className="flex-1 rounded-xl py-3 text-sm font-semibold text-white disabled:opacity-40"
                  style={{ backgroundColor: primary }}
                >
                  {busy ? "Please wait…" : "Continue to payment"}
                </button>
              </div>
            </div>
          )}

          {view === "pay" && (
            <div className="space-y-4 text-center">
              <div className="mx-auto grid h-12 w-12 place-items-center rounded-full text-2xl" style={{ backgroundColor: `${primary}1a` }}>💳</div>
              <h2 className="text-lg font-bold text-gray-900">Pay {formatINR(orderAmount)}</h2>
              <p className="text-sm text-gray-500">Sandbox payment (test mode — no real money is charged).</p>
              {error && <p className="text-sm text-red-500">{error}</p>}
              {payFailed && <p className="text-sm text-red-500">Payment failed. Please try again.</p>}
              <button onClick={() => pay("success")} disabled={busy} className="w-full rounded-xl py-3 text-sm font-semibold text-white disabled:opacity-40" style={{ backgroundColor: primary }}>
                {busy ? "Processing…" : `Pay ${formatINR(orderAmount)}`}
              </button>
              <button onClick={() => pay("fail")} disabled={busy} className="w-full rounded-xl border py-2.5 text-xs font-medium text-gray-500">
                Simulate a failed payment
              </button>
            </div>
          )}

          {view === "done" && (
            <div className="space-y-3 text-center">
              <div className="mx-auto grid h-14 w-14 place-items-center rounded-full bg-green-100 text-3xl">✅</div>
              <h2 className="text-lg font-bold text-gray-900">Thank you!</h2>
              <p className="text-sm text-gray-600">
                Your {hasBooking ? "booking" : "order"} is confirmed. We&apos;ll send updates to your WhatsApp.
              </p>
              <p className="text-xs text-gray-400">Order ref: {orderRef.slice(0, 8)}</p>
              <button onClick={() => setView("store")} className="mt-2 w-full rounded-xl py-3 text-sm font-semibold text-white" style={{ backgroundColor: primary }}>
                Continue shopping
              </button>
            </div>
          )}
        </Overlay>
      )}

      {/* Customer account (per-store): login / signup / profile / addresses / orders.
          Never on a landing site (no accounts). */}
      {!landing && accountOpen && (
        <CustomerAccount
          slug={slug}
          primary={primary}
          token={custToken}
          customer={customer}
          addresses={addresses}
          orders={myOrders}
          onAuthed={onAuthed}
          onLogout={onLogout}
          onChanged={() => custToken && refreshAccount(custToken)}
          onClose={() => setAccountOpen(false)}
        />
      )}
    </div>
  );
}

// text-base (16px): iOS Safari auto-zooms a focused input under 16px — every storefront
// checkout field uses this const so bumping it here fixes the zoom for all of them.
const inp = "w-full rounded-lg border border-gray-300 px-3 py-2.5 text-base text-gray-900 focus:outline-none focus:ring-2 focus:ring-gray-200";

// Row is one line of the checkout order summary (label … value).
function Row({ label, value, accent }: { label: string; value: string; accent?: string }) {
  return (
    <div className="flex items-center justify-between">
      <span>{label}</span>
      <span className="font-medium tabular-nums" style={accent ? { color: accent } : undefined}>{value}</span>
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="mb-1 block text-xs font-semibold uppercase tracking-wide text-gray-500">{label}</label>
      {children}
    </div>
  );
}

// AddressFields collects a proper Indian delivery address. Entering a 6-digit PIN
// auto-fills city + state and offers the locality list via the free, key-less
// India Post API (api.postalpincode.in); everything stays manually editable if the
// lookup fails. The parent composes these into one address string for the order.
type PinResp = { Status: string; PostOffice?: { Name: string; District: string; State: string }[] };
function AddressFields({ value, onChange }: { value: Addr; onChange: (a: Addr) => void }) {
  const [loading, setLoading] = useState(false);
  const [areas, setAreas] = useState<string[]>([]);
  const [pinErr, setPinErr] = useState<string | null>(null);

  const lookup = async (pin: string) => {
    setLoading(true);
    setPinErr(null);
    try {
      const r = await fetch(`https://api.postalpincode.in/pincode/${pin}`);
      const data = (await r.json()) as PinResp[];
      const rec = data?.[0];
      if (rec?.Status === "Success" && rec.PostOffice?.length) {
        const po = rec.PostOffice;
        onChange({ ...value, pincode: pin, city: po[0].District, state: po[0].State, area: value.area || po[0].Name });
        setAreas(po.map((x) => x.Name));
      } else {
        setAreas([]);
        setPinErr("Couldn't find that PIN — please fill city & state below.");
      }
    } catch {
      setAreas([]);
      setPinErr("Lookup failed — please fill city & state below.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <Field label="Flat / House no., Building, Street *">
        <textarea rows={2} className={inp} placeholder="e.g. 12B, Green Residency, MG Road" value={value.line1} onChange={(e) => onChange({ ...value, line1: e.target.value })} />
      </Field>
      <div className="grid grid-cols-2 gap-3">
        <Field label="Pincode *">
          <input
            className={inp}
            inputMode="numeric"
            maxLength={6}
            placeholder="6-digit PIN"
            value={value.pincode}
            onChange={(e) => {
              const pin = e.target.value.replace(/\D/g, "").slice(0, 6);
              onChange({ ...value, pincode: pin });
              if (pin.length === 6) lookup(pin);
              else { setAreas([]); setPinErr(null); }
            }}
          />
          {loading && <p className="mt-1 text-xs text-gray-400">Looking up…</p>}
          {pinErr && <p className="mt-1 text-xs text-amber-600">{pinErr}</p>}
        </Field>
        <Field label="Area / Locality">
          {areas.length > 1 ? (
            <select className={inp} value={value.area} onChange={(e) => onChange({ ...value, area: e.target.value })}>
              {!value.area && <option value="">Select…</option>}
              {areas.map((a) => <option key={a} value={a}>{a}</option>)}
            </select>
          ) : (
            <input className={inp} placeholder="Locality" value={value.area} onChange={(e) => onChange({ ...value, area: e.target.value })} />
          )}
        </Field>
      </div>
      <div className="grid grid-cols-2 gap-3">
        <Field label="City *"><input className={inp} value={value.city} onChange={(e) => onChange({ ...value, city: e.target.value })} /></Field>
        <Field label="State *"><input className={inp} value={value.state} onChange={(e) => onChange({ ...value, state: e.target.value })} /></Field>
      </div>
    </>
  );
}

function Drawer({ title, onClose, children }: { title: string; onClose: () => void; children: React.ReactNode }) {
  return (
    // z-50: above the product page's sticky buy bar + the floating WhatsApp FAB (both z-30).
    <div className="fixed inset-0 z-50 flex justify-end bg-black/50" onClick={onClose}>
      <div className="h-full w-full max-w-sm overflow-y-auto bg-white p-5" onClick={(e) => e.stopPropagation()}>
        <div className="mb-4 flex items-center justify-between">
          <h2 className="text-base font-bold text-gray-900">{title}</h2>
          <button onClick={onClose} className="text-gray-400">✕</button>
        </div>
        {children}
      </div>
    </div>
  );
}

function Overlay({ onClose, children }: { onClose?: () => void; children: React.ReactNode }) {
  return (
    // z-50: above the product page's sticky buy bar + the floating WhatsApp FAB (both z-30).
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4" onClick={onClose}>
      <div className="w-full max-w-md rounded-2xl bg-white p-6" onClick={(e) => e.stopPropagation()}>{children}</div>
    </div>
  );
}
