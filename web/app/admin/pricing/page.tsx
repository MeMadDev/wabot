"use client";

import { useEffect, useState } from "react";
import { api, type ProductPrice } from "@/lib/api";

// Admin price-book editor (PRODUCTS_PLAN P-D7). Prices are stored in paise; the UI
// edits whole rupees. Status controls whether a product is buyable / coming soon.

type Row = {
  sku: string;
  name: string;
  monthly: string; // rupees, as typed
  yearly: string;
  quarterly: string; // rupees TOTAL for 3 months
  status: ProductPrice["status"];
  saving: boolean;
  saved: boolean;
  error: string | null;
};

const STATUS_OPTIONS: { value: ProductPrice["status"]; label: string }[] = [
  { value: "live", label: "Live (buyable)" },
  { value: "coming_soon", label: "Coming soon" },
  { value: "hidden", label: "Hidden" },
];

function toRow(p: ProductPrice): Row {
  return {
    sku: p.sku,
    name: p.name,
    monthly: String(Math.round(p.monthly_paise / 100)),
    yearly: String(Math.round(p.yearly_paise / 100)),
    quarterly: String(Math.round((p.quarterly_paise ?? 0) / 100)),
    status: p.status,
    saving: false,
    saved: false,
    error: null,
  };
}

export default function AdminPricing() {
  const [rows, setRows] = useState<Row[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .adminGetPricing()
      .then((r) => {
        setRows(r.products.map(toRow));
        setLoading(false);
      })
      .catch((e) => {
        setError(e.message);
        setLoading(false);
      });
  }, []);

  const patch = (sku: string, p: Partial<Row>) =>
    setRows((rs) => rs.map((r) => (r.sku === sku ? { ...r, ...p, saved: false } : r)));

  const save = async (row: Row) => {
    const monthly = Math.round(Number(row.monthly));
    const yearly = Math.round(Number(row.yearly));
    const quarterly = Math.round(Number(row.quarterly));
    if (![monthly, yearly, quarterly].every((n) => Number.isFinite(n) && n >= 0)) {
      patch(row.sku, { error: "Enter a valid price in ₹." });
      return;
    }
    patch(row.sku, { saving: true, error: null });
    try {
      await api.adminSetPrice(row.sku, {
        name: row.name,
        monthly_paise: monthly * 100,
        yearly_paise: yearly * 100,
        quarterly_paise: quarterly * 100,
        status: row.status,
      });
      patch(row.sku, { saving: false, saved: true });
    } catch (e) {
      patch(row.sku, { saving: false, error: (e as Error).message });
    }
  };

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-4xl mx-auto space-y-6 animate-fade-up">
      <div>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>
          Product pricing
        </h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          Both fields are the <strong>monthly</strong> price. <strong>Monthly plan</strong> = billed
          every month (autopay). <strong>Yearly plan</strong> = the discounted monthly rate, charged{" "}
          <strong>once a year</strong> as ×12. Changes apply everywhere instantly.
        </p>
      </div>

      {error && (
        <div
          className="rounded-xl px-4 py-3 text-sm"
          style={{ backgroundColor: "rgba(248,113,113,0.08)", border: "1px solid rgba(248,113,113,0.2)", color: "#f87171" }}
        >
          {error}
        </div>
      )}

      {loading ? (
        <p className="text-sm py-8 text-center" style={{ color: "var(--text-muted)" }}>Loading pricing…</p>
      ) : (
        <div className="space-y-3">
          {rows.map((row) => {
            const bundle = row.sku === "all_access";
            return (
              <div
                key={row.sku}
                className="rounded-2xl p-5"
                style={{
                  backgroundColor: "var(--bg-card)",
                  border: `1px solid ${bundle ? "rgba(84, 72, 217,0.35)" : "var(--border)"}`,
                }}
              >
                <div className="flex items-center justify-between gap-3 flex-wrap">
                  <div>
                    <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
                      {row.name || row.sku}
                    </p>
                    <p className="text-xs font-mono mt-0.5" style={{ color: "var(--text-muted)" }}>{row.sku}</p>
                  </div>
                  <select
                    value={row.status}
                    onChange={(e) => patch(row.sku, { status: e.target.value as ProductPrice["status"] })}
                    className="rounded-xl px-3 py-2 text-sm focus:outline-none"
                    style={{ backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
                  >
                    {STATUS_OPTIONS.map((o) => (
                      <option key={o.value} value={o.value}>{o.label}</option>
                    ))}
                  </select>
                </div>

                <div className="mt-4 grid grid-cols-1 sm:grid-cols-4 gap-3 items-end">
                  <PriceField
                    label="Monthly plan · ₹/mo"
                    value={row.monthly}
                    onChange={(v) => patch(row.sku, { monthly: v })}
                  />
                  <PriceField
                    label="Yearly plan · ₹/mo"
                    hint={
                      Number(row.yearly) > 0
                        ? `Charged once: ₹${(Math.round(Number(row.yearly)) * 12).toLocaleString("en-IN")}/yr`
                        : "Discounted monthly rate; billed once as ×12"
                    }
                    value={row.yearly}
                    onChange={(v) => patch(row.sku, { yearly: v })}
                  />
                  <PriceField
                    label="3-month package · ₹ total"
                    hint={Number(row.quarterly) > 0 ? "Charged once for 3 months" : "0 = not offered"}
                    value={row.quarterly}
                    onChange={(v) => patch(row.sku, { quarterly: v })}
                  />
                  <div className="flex items-center gap-3">
                    <button
                      onClick={() => save(row)}
                      disabled={row.saving}
                      className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
                      style={{ backgroundColor: "var(--brand)" }}
                    >
                      {row.saving ? "Saving…" : "Save"}
                    </button>
                    {row.saved && <span className="text-xs font-semibold" style={{ color: "#10b981" }}>Saved ✓</span>}
                  </div>
                </div>
                {row.error && (
                  <p className="mt-2 text-xs" style={{ color: "#f87171" }}>{row.error}</p>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

function PriceField({
  label,
  hint,
  value,
  onChange,
}: {
  label: string;
  hint?: string;
  value: string;
  onChange: (v: string) => void;
}) {
  return (
    <div>
      <label className="block text-xs font-semibold uppercase tracking-wider mb-1.5" style={{ color: "var(--text-muted)" }}>
        {label}
      </label>
      <input
        type="number"
        min={0}
        inputMode="numeric"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none"
        style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
      />
      {hint && (
        <p className="mt-1 text-[11px]" style={{ color: "var(--text-muted)" }}>
          {hint}
        </p>
      )}
    </div>
  );
}
