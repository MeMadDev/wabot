"use client";

import { useState } from "react";
import { api, formatINR, type Order, type StoreAddress, type StoreCustomer } from "@/lib/api";

// CustomerAccount is the storefront account panel (per-store buyer accounts, W-E).
// Logged out → login / sign-up. Logged in → profile, saved addresses, order history,
// logout. It calls the public account API with the bearer token and asks the parent
// to refresh after changes. Optional: guests can still check out without an account.
export default function CustomerAccount({
  slug,
  primary,
  token,
  customer,
  addresses,
  orders,
  onAuthed,
  onLogout,
  onChanged,
  onClose,
}: {
  slug: string;
  primary: string;
  token: string | null;
  customer: StoreCustomer | null;
  addresses: StoreAddress[];
  orders: Order[];
  onAuthed: (token: string, customer: StoreCustomer) => void;
  onLogout: () => void;
  onChanged: () => void;
  onClose: () => void;
}) {
  const loggedIn = !!token && !!customer;
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4" onClick={onClose}>
      <div className="max-h-[90vh] w-full max-w-md overflow-y-auto rounded-2xl bg-white p-6" onClick={(e) => e.stopPropagation()}>
        <div className="mb-4 flex items-center justify-between">
          <h2 className="text-lg font-bold text-gray-900">{loggedIn ? "My account" : "Your account"}</h2>
          <button onClick={onClose} className="text-gray-400">✕</button>
        </div>
        {loggedIn ? (
          <AccountPanel slug={slug} primary={primary} token={token!} customer={customer!} addresses={addresses} orders={orders} onLogout={onLogout} onChanged={onChanged} />
        ) : (
          <AuthForms slug={slug} primary={primary} onAuthed={onAuthed} />
        )}
      </div>
    </div>
  );
}

// text-base (16px): keeps iOS Safari from auto-zooming on focus (email/password/etc.).
const inp = "w-full rounded-lg border border-gray-300 px-3 py-2.5 text-base text-gray-900 focus:outline-none focus:ring-2 focus:ring-gray-200";

function AuthForms({ slug, primary, onAuthed }: { slug: string; primary: string; onAuthed: (token: string, c: StoreCustomer) => void }) {
  const [mode, setMode] = useState<"login" | "signup">("login");
  const [form, setForm] = useState({ email: "", password: "", name: "", phone: "" });
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const submit = async () => {
    setBusy(true);
    setErr(null);
    try {
      const res = mode === "login"
        ? await api.storefrontLogin(slug, { email: form.email, password: form.password })
        : await api.storefrontSignup(slug, form);
      onAuthed(res.token, res.customer);
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-3">
      <div className="flex rounded-lg border border-gray-200 p-0.5 text-sm">
        {(["login", "signup"] as const).map((m) => (
          <button key={m} onClick={() => setMode(m)} className="flex-1 rounded-md py-1.5 font-medium capitalize" style={mode === m ? { backgroundColor: primary, color: "#fff" } : { color: "#6b7280" }}>
            {m === "login" ? "Log in" : "Sign up"}
          </button>
        ))}
      </div>
      <p className="text-xs text-gray-500">Save your details for faster checkout and to track your orders.</p>
      {mode === "signup" && (
        <>
          <input className={inp} placeholder="Full name" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
          <input className={inp} placeholder="Phone (WhatsApp)" value={form.phone} onChange={(e) => setForm({ ...form, phone: e.target.value })} />
        </>
      )}
      <input className={inp} type="email" placeholder="Email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
      <input className={inp} type="password" placeholder={mode === "signup" ? "Password (min 8 characters)" : "Password"} value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} />
      {err && <p className="text-sm text-red-500">{err}</p>}
      <button onClick={submit} disabled={busy || !form.email || !form.password} className="w-full rounded-xl py-3 text-sm font-semibold text-white disabled:opacity-40" style={{ backgroundColor: primary }}>
        {busy ? "Please wait…" : mode === "login" ? "Log in" : "Create account"}
      </button>
    </div>
  );
}

function AccountPanel({
  slug, primary, token, customer, addresses, orders, onLogout, onChanged,
}: {
  slug: string; primary: string; token: string; customer: StoreCustomer; addresses: StoreAddress[]; orders: Order[];
  onLogout: () => void; onChanged: () => void;
}) {
  const [newAddr, setNewAddr] = useState("");
  const [busy, setBusy] = useState(false);

  const addAddress = async () => {
    if (!newAddr.trim()) return;
    setBusy(true);
    try { await api.storefrontAddAddress(slug, token, { label: "", address: newAddr.trim() }); setNewAddr(""); onChanged(); }
    catch (e) { alert((e as Error).message); }
    finally { setBusy(false); }
  };
  const delAddress = async (id: string) => {
    try { await api.storefrontDeleteAddress(slug, token, id); onChanged(); }
    catch (e) { alert((e as Error).message); }
  };

  return (
    <div className="space-y-5">
      <div className="rounded-xl bg-gray-50 p-3 text-sm">
        <div className="font-semibold text-gray-900">{customer.name || "Welcome"}</div>
        <div className="text-gray-500">{customer.email}</div>
        {customer.phone && <div className="text-gray-500">{customer.phone}</div>}
      </div>

      <div>
        <div className="mb-2 text-xs font-bold uppercase tracking-wide text-gray-500">Saved addresses</div>
        <div className="space-y-1.5">
          {addresses.length === 0 && <p className="text-xs text-gray-400">No saved addresses yet.</p>}
          {addresses.map((a) => (
            <div key={a.id} className="flex items-start justify-between gap-2 rounded-lg border border-gray-200 p-2 text-sm">
              <span className="text-gray-700">{a.address}</span>
              <button onClick={() => delAddress(a.id)} className="shrink-0 text-xs text-red-400">Remove</button>
            </div>
          ))}
        </div>
        <div className="mt-2 flex gap-2">
          <input className={inp} placeholder="Add a delivery address" value={newAddr} onChange={(e) => setNewAddr(e.target.value)} />
          <button onClick={addAddress} disabled={busy || !newAddr.trim()} className="shrink-0 rounded-lg px-3 text-sm font-semibold text-white disabled:opacity-40" style={{ backgroundColor: primary }}>Add</button>
        </div>
      </div>

      <div>
        <div className="mb-2 text-xs font-bold uppercase tracking-wide text-gray-500">My orders</div>
        <div className="space-y-1.5">
          {orders.length === 0 && <p className="text-xs text-gray-400">No orders yet.</p>}
          {orders.map((o) => (
            <div key={o.id} className="flex items-center justify-between rounded-lg border border-gray-200 p-2 text-sm">
              <div>
                <div className="font-medium text-gray-900">{formatINR(o.amount)}</div>
                <div className="text-xs text-gray-400">#{o.id.slice(0, 8)} · {o.created_at?.slice(0, 10)}</div>
              </div>
              <span className="rounded-full px-2 py-0.5 text-xs font-semibold capitalize" style={{ backgroundColor: `${primary}1a`, color: primary }}>{o.status}</span>
            </div>
          ))}
        </div>
      </div>

      <button onClick={onLogout} className="w-full rounded-xl border border-gray-300 py-2.5 text-sm font-medium text-gray-600">Log out</button>
    </div>
  );
}
