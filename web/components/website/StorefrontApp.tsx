"use client";

import { useEffect, useMemo, useState } from "react";
import { api, formatINR, type Product, type WebsiteConfig } from "@/lib/api";
import SiteRenderer from "@/components/website/SiteRenderer";

// StorefrontApp wraps the presentational SiteRenderer with the live commerce
// flow: product modal → cart → checkout → sandbox payment → confirmation. Cart
// state lives client-side; the order AMOUNT is computed server-side at checkout
// (never trusted from here).

type CartLine = { product: Product; qty: number };
type View = "store" | "checkout" | "pay" | "done";

// client-side paise for display previews only (server recomputes authoritatively).
function priceToPaise(s?: string): number {
  if (!s) return 0;
  const m = s.replace(/,/g, "").match(/[0-9]+(\.[0-9]{1,2})?/);
  return m ? Math.round(parseFloat(m[0]) * 100) : 0;
}

export default function StorefrontApp({
  slug,
  config,
  products,
  preview = false,
}: {
  slug: string;
  config: WebsiteConfig;
  products: Product[];
  // preview = true on the in-app Preview tab: the full shopping experience works
  // (modal, cart, checkout, pay) but is SIMULATED — no real order is placed (the
  // site may be an unpublished draft with no slug). The published store uses the
  // real APIs (preview = false).
  preview?: boolean;
}) {
  const primary = config.theme?.primary || "#b45309";
  const [cart, setCart] = useState<CartLine[]>([]);
  const [modal, setModal] = useState<Product | null>(null);
  const [cartOpen, setCartOpen] = useState(false);
  const [view, setView] = useState<View>("store");

  // checkout / order state
  const [form, setForm] = useState({ name: "", phone: "", address: "", note: "" });
  const [orderRef, setOrderRef] = useState("");
  const [orderAmount, setOrderAmount] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [payFailed, setPayFailed] = useState(false);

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
  const subtotal = useMemo(() => cart.reduce((s, l) => s + priceToPaise(l.product.price) * l.qty, 0), [cart]);
  const hasBooking = cart.some((l) => l.product.kind === "service");

  const addToCart = (p: Product, qty = 1) => {
    setCart((c) => {
      const i = c.findIndex((l) => l.product.id === p.id);
      if (i >= 0) {
        const next = [...c];
        next[i] = { ...next[i], qty: next[i].qty + qty };
        return next;
      }
      return [...c, { product: p, qty }];
    });
  };
  const setQty = (id: number | undefined, qty: number) =>
    setCart((c) => c.flatMap((l) => (l.product.id === id ? (qty <= 0 ? [] : [{ ...l, qty }]) : [l])));

  const placeOrder = async () => {
    setBusy(true);
    setError(null);
    try {
      if (preview) {
        // Simulate — no published slug / no real order on the preview tab.
        setOrderRef("preview");
        setOrderAmount(subtotal);
        setView("pay");
        setPayFailed(false);
        return;
      }
      const res = await api.createOrder(slug, {
        items: cart.map((l) => ({ product_id: l.product.id!, qty: l.qty })),
        customer: { name: form.name, phone: form.phone, address: form.address },
        note: form.note,
      });
      setOrderRef(res.ref);
      setOrderAmount(res.amount);
      setView("pay");
      setPayFailed(false);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const pay = async (outcome: "success" | "fail") => {
    setBusy(true);
    setError(null);
    try {
      if (preview) {
        if (outcome === "fail") { setPayFailed(true); return; }
        setCart([]);
        setView("done");
        return;
      }
      await api.startPayment(slug, orderRef); // create the intent (sandbox)
      const res = await api.confirmPayment(slug, orderRef, outcome);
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
          👁 Preview — the full shopping flow works here, but orders are simulated. Publish to take real orders.
        </div>
      )}
      <SiteRenderer
        config={config}
        products={products}
        interactive
        cartCount={cartCount}
        onCartClick={() => setCartOpen(true)}
        onProductClick={(p) => setModal(p)}
      />

      {/* Product modal */}
      {modal && (
        <ProductModal
          product={modal}
          primary={primary}
          onClose={() => setModal(null)}
          onAdd={(qty) => { addToCart(modal, qty); setModal(null); setCartOpen(true); }}
          onBuyNow={(qty) => { addToCart(modal, qty); setModal(null); setView("checkout"); }}
        />
      )}

      {/* Cart drawer */}
      {cartOpen && view === "store" && (
        <Drawer title="Your cart" onClose={() => setCartOpen(false)}>
          {cart.length === 0 ? (
            <p className="text-sm text-gray-500">Your cart is empty.</p>
          ) : (
            <>
              <div className="space-y-3">
                {cart.map((l) => (
                  <div key={l.product.id} className="flex items-center gap-3">
                    {l.product.image_url ? (
                      // eslint-disable-next-line @next/next/no-img-element
                      <img src={l.product.image_url} alt={l.product.name} className="h-14 w-14 rounded-lg object-cover" />
                    ) : (
                      <div className="h-14 w-14 rounded-lg bg-gray-100" />
                    )}
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-sm font-semibold text-gray-900">{l.product.name}</div>
                      <div className="text-xs text-gray-500">{l.product.price}</div>
                      <div className="mt-1 flex items-center gap-2">
                        <button onClick={() => setQty(l.product.id, l.qty - 1)} className="h-6 w-6 rounded border text-gray-600">−</button>
                        <span className="text-sm tabular-nums">{l.qty}</span>
                        <button onClick={() => setQty(l.product.id, l.qty + 1)} className="h-6 w-6 rounded border text-gray-600">+</button>
                      </div>
                    </div>
                  </div>
                ))}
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

      {/* Checkout / Pay / Done overlay */}
      {view !== "store" && (
        <Overlay onClose={view === "done" ? () => setView("store") : undefined}>
          {view === "checkout" && (
            <div className="space-y-4">
              <h2 className="text-lg font-bold text-gray-900">{hasBooking ? "Your booking details" : "Delivery details"}</h2>
              {error && <p className="text-sm text-red-500">{error}</p>}
              <Field label="Full name *"><input className={inp} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></Field>
              <Field label="WhatsApp number *"><input className={inp} placeholder="+91…" value={form.phone} onChange={(e) => setForm({ ...form, phone: e.target.value })} /></Field>
              <Field label={hasBooking ? "Address (optional)" : "Delivery address"}><textarea rows={2} className={inp} value={form.address} onChange={(e) => setForm({ ...form, address: e.target.value })} /></Field>
              {hasBooking && (
                <Field label="Preferred date / time & notes"><textarea rows={2} className={inp} placeholder="e.g. Sat 5pm, bridal trial" value={form.note} onChange={(e) => setForm({ ...form, note: e.target.value })} /></Field>
              )}
              <div className="flex items-center justify-between border-t pt-4 text-sm font-semibold text-gray-900">
                <span>Total</span><span>{formatINR(subtotal)}</span>
              </div>
              <div className="flex gap-2">
                <button onClick={() => setView("store")} className="rounded-xl border px-4 py-3 text-sm font-medium text-gray-600">Back</button>
                <button
                  onClick={placeOrder}
                  disabled={busy || !form.name.trim() || !form.phone.trim()}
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
    </div>
  );
}

const inp = "w-full rounded-lg border border-gray-300 px-3 py-2.5 text-sm text-gray-900 focus:outline-none focus:ring-2 focus:ring-gray-200";

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="mb-1 block text-xs font-semibold uppercase tracking-wide text-gray-500">{label}</label>
      {children}
    </div>
  );
}

function ProductModal({
  product,
  primary,
  onClose,
  onAdd,
  onBuyNow,
}: {
  product: Product;
  primary: string;
  onClose: () => void;
  onAdd: (qty: number) => void;
  onBuyNow: (qty: number) => void;
}) {
  const gallery = product.images && product.images.length ? product.images : product.image_url ? [product.image_url] : [];
  const [active, setActive] = useState(0);
  const [qty, setQty] = useState(1);
  const isService = product.kind === "service";

  return (
    <div className="fixed inset-0 z-40 flex items-end justify-center bg-black/60 p-0 sm:items-center sm:p-4" onClick={onClose}>
      <div className="max-h-[92vh] w-full max-w-3xl overflow-y-auto rounded-t-2xl bg-white sm:rounded-2xl" onClick={(e) => e.stopPropagation()}>
        <div className="grid gap-0 sm:grid-cols-2">
          {/* Gallery */}
          <div className="bg-gray-50 p-4">
            {gallery[active] ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img src={gallery[active]} alt={product.name} className="aspect-square w-full rounded-xl object-cover" />
            ) : (
              <div className="grid aspect-square w-full place-items-center rounded-xl bg-gray-100 text-gray-400">No image</div>
            )}
            {gallery.length > 1 && (
              <div className="mt-3 flex gap-2 overflow-x-auto">
                {gallery.map((g, i) => (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img key={i} src={g} alt="" onClick={() => setActive(i)} className={`h-14 w-14 shrink-0 cursor-pointer rounded-lg object-cover ${i === active ? "ring-2" : "opacity-70"}`} style={i === active ? { boxShadow: `0 0 0 2px ${primary}` } : {}} />
                ))}
              </div>
            )}
          </div>
          {/* Details */}
          <div className="flex flex-col p-5">
            <div className="flex items-start justify-between">
              <h2 className="text-xl font-bold text-gray-900">{product.name}</h2>
              <button onClick={onClose} className="text-gray-400">✕</button>
            </div>
            {product.category && <div className="mt-0.5 text-xs text-gray-400">{product.category}</div>}
            {product.price && <div className="mt-3 text-2xl font-extrabold" style={{ color: primary }}>{product.price}</div>}
            {product.description && <p className="mt-3 text-sm leading-relaxed text-gray-600">{product.description}</p>}

            {!isService && (
              <div className="mt-5 flex items-center gap-3">
                <span className="text-sm text-gray-500">Qty</span>
                <button onClick={() => setQty(Math.max(1, qty - 1))} className="h-8 w-8 rounded-lg border text-gray-600">−</button>
                <span className="w-6 text-center text-sm tabular-nums">{qty}</span>
                <button onClick={() => setQty(qty + 1)} className="h-8 w-8 rounded-lg border text-gray-600">+</button>
              </div>
            )}

            <div className="mt-auto flex gap-2 pt-6">
              {isService ? (
                <button onClick={() => onBuyNow(1)} className="flex-1 rounded-xl py-3 text-sm font-semibold text-white" style={{ backgroundColor: primary }}>
                  Book now
                </button>
              ) : (
                <>
                  <button onClick={() => onAdd(qty)} className="flex-1 rounded-xl border py-3 text-sm font-semibold" style={{ color: primary, borderColor: primary }}>
                    Add to cart
                  </button>
                  <button onClick={() => onBuyNow(qty)} className="flex-1 rounded-xl py-3 text-sm font-semibold text-white" style={{ backgroundColor: primary }}>
                    Order now
                  </button>
                </>
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

function Drawer({ title, onClose, children }: { title: string; onClose: () => void; children: React.ReactNode }) {
  return (
    <div className="fixed inset-0 z-40 flex justify-end bg-black/50" onClick={onClose}>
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
    <div className="fixed inset-0 z-40 flex items-center justify-center bg-black/60 p-4" onClick={onClose}>
      <div className="w-full max-w-md rounded-2xl bg-white p-6" onClick={(e) => e.stopPropagation()}>{children}</div>
    </div>
  );
}
