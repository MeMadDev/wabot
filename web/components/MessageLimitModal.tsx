"use client";

import { useCallback, useEffect, useState } from "react";
import { api, type WhatsAppUsage } from "@/lib/api";
import { SUPPORT_EMAIL } from "@/lib/config";
import { loadRazorpay } from "@/lib/razorpay";

// Opens when this month's WhatsApp messages are used up (real sends are then
// stopped) — on load / every 5 min / on focus, or immediately when any API call
// returns 402 code "message_limit". Lets the owner buy 1,000-message packs.
const PACK_CHOICES = [1, 5, 10];
const POLL_MS = 5 * 60 * 1000;

export default function MessageLimitModal() {
  const [usage, setUsage] = useState<WhatsAppUsage | null>(null);
  const [open, setOpen] = useState(false);
  const [packs, setPacks] = useState(1);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState("");

  const refresh = useCallback(async (force = false) => {
    try {
      const u = await api.getWhatsAppUsage();
      setUsage(u);
      const limited = u.metered && u.enforced && u.live && u.remaining <= 0;
      const dismissed = sessionStorage.getItem(`msglimit-dismissed-${u.month}`) === "1";
      if (limited && (force || !dismissed)) setOpen(true);
    } catch {
      /* not signed in / offline — try again later */
    }
  }, []);

  useEffect(() => {
    void refresh();
    const t = setInterval(() => void refresh(), POLL_MS);
    const onFocus = () => void refresh();
    const onLimit = () => void refresh(true);
    window.addEventListener("focus", onFocus);
    window.addEventListener("smartseller:message-limit", onLimit);
    return () => {
      clearInterval(t);
      window.removeEventListener("focus", onFocus);
      window.removeEventListener("smartseller:message-limit", onLimit);
    };
  }, [refresh]);

  if (!open || !usage) return null;

  const close = () => {
    sessionStorage.setItem(`msglimit-dismissed-${usage.month}`, "1");
    setOpen(false);
    setMsg("");
  };
  const rupees = (paise: number) => `₹${(paise / 100).toLocaleString("en-IN")}`;
  const monthName = new Date(`${usage.month}-01T00:00:00`).toLocaleDateString("en-IN", { month: "long" });

  const buy = async () => {
    setBusy(true);
    setMsg("");
    try {
      await loadRazorpay();
      const co = await api.messagePackCheckout(packs);
      const rzp = new window.Razorpay!({
        key: co.key_id,
        order_id: co.razorpay_order_id,
        amount: co.amount,
        currency: co.currency,
        name: "SmartSeller",
        description: `${(packs * usage.pack_size).toLocaleString("en-IN")} WhatsApp messages`,
        theme: { color: "#5448d9" },
        handler: async (resp: unknown) => {
          const r = resp as { razorpay_order_id: string; razorpay_payment_id: string; razorpay_signature: string };
          try {
            const out = await api.messagePackVerify(r);
            setUsage(out.usage);
            setMsg(`Added ${out.added.toLocaleString("en-IN")} messages — your bot is replying again.`);
            setTimeout(() => setOpen(false), 2500);
          } catch (e) {
            setMsg((e as Error).message);
          } finally {
            setBusy(false);
          }
        },
        modal: { ondismiss: () => setBusy(false) },
      });
      rzp.on("payment.failed", () => {
        setMsg("Payment failed. Please try again.");
        setBusy(false);
      });
      rzp.open();
    } catch (e) {
      setMsg((e as Error).message);
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-[100] flex items-center justify-center p-4" role="dialog" aria-modal="true">
      <button aria-label="Close" onClick={close} className="absolute inset-0 bg-black/60 backdrop-blur-sm" />
      <div
        className="relative w-full max-w-md max-h-[90dvh] overflow-y-auto rounded-2xl p-6 animate-fade-up"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <div className="w-12 h-12 rounded-2xl flex items-center justify-center text-2xl mb-4" style={{ backgroundColor: "var(--brand-soft)" }}>
          💬
        </div>
        <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>
          You&apos;ve used all {usage.limit.toLocaleString("en-IN")} WhatsApp messages for {monthName}
        </h2>
        <p className="mt-2 text-sm" style={{ color: "var(--text-muted)" }}>
          Your bot has <strong style={{ color: "var(--danger)" }}>stopped replying to customers</strong> until you add
          more messages. Each pack adds {usage.pack_size.toLocaleString("en-IN")} messages for{" "}
          {rupees(usage.pack_price_paise)}, valid this month.
        </p>

        {usage.can_buy ? (
          <>
            <div className="mt-5 grid grid-cols-3 gap-2">
              {PACK_CHOICES.map((n) => (
                <button
                  key={n}
                  onClick={() => setPacks(n)}
                  className="rounded-xl py-3 text-sm font-semibold transition-all"
                  style={{
                    border: `1px solid ${packs === n ? "var(--brand)" : "var(--border)"}`,
                    backgroundColor: packs === n ? "var(--brand-soft)" : "transparent",
                    color: "var(--text-primary)",
                  }}
                >
                  {(n * usage.pack_size).toLocaleString("en-IN")}
                  <span className="block text-xs font-normal" style={{ color: "var(--text-muted)" }}>
                    {rupees(n * usage.pack_price_paise)}
                  </span>
                </button>
              ))}
            </div>
            <div className="mt-5 flex items-center gap-3">
              <button
                onClick={buy}
                disabled={busy}
                className="flex-1 rounded-xl py-3 text-sm font-semibold text-white transition-all hover:opacity-90 disabled:opacity-60"
                style={{ backgroundColor: "var(--brand)" }}
              >
                {busy ? "Opening payment…" : `Pay ${rupees(packs * usage.pack_price_paise)}`}
              </button>
              <button
                onClick={close}
                className="rounded-xl px-4 py-3 text-sm font-semibold transition-all hover:bg-[var(--bg-hover)]"
                style={{ color: "var(--text-muted)", border: "1px solid var(--border)" }}
              >
                Later
              </button>
            </div>
          </>
        ) : (
          <p className="mt-5 text-sm" style={{ color: "var(--text-secondary)" }}>
            Online payment isn&apos;t set up yet — email{" "}
            <a href={`mailto:${SUPPORT_EMAIL}?subject=Add%20WhatsApp%20messages`} className="underline" style={{ color: "var(--brand)" }}>
              {SUPPORT_EMAIL}
            </a>{" "}
            and we&apos;ll add messages for you.
          </p>
        )}
        {msg && (
          <p className="mt-3 text-xs font-medium" role="status" style={{ color: "var(--text-secondary)" }}>
            {msg}
          </p>
        )}
      </div>
    </div>
  );
}
