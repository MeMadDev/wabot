"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { api, type Product } from "@/lib/api";

const inputCls = "w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all";
const inputStyle = {
  backgroundColor: "var(--bg-app)",
  color: "var(--text-primary)",
  border: "1px solid var(--border)",
};

function blank(): Product {
  return { name: "", price: "", image_url: "", buy_url: "", category: "", description: "", active: true };
}

export default function Products() {
  const { id } = useParams<{ id: string }>();
  const [products, setProducts] = useState<Product[] | null>(null);
  const [editing, setEditing] = useState<Product | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = () =>
    api.listProducts(id).then(setProducts).catch((e) => setError(e.message));

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  const save = async () => {
    if (!editing || !editing.name.trim()) return;
    try {
      await api.saveProduct(id, editing);
      setEditing(null);
      load();
    } catch (e) {
      alert((e as Error).message);
    }
  };

  const remove = async (pid?: number) => {
    if (!pid || !confirm("Delete this product?")) return;
    try {
      await api.deleteProduct(id, pid);
      load();
    } catch (e) {
      alert((e as Error).message);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-4">
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>
          The catalogue the bot shows — exact prices & photos. The AI sends them as tappable cards and never invents prices.
        </p>
        <button
          onClick={() => setEditing(blank())}
          className="shrink-0 rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all hover:opacity-90"
          style={{ backgroundColor: "var(--brand)" }}
        >
          + Add
        </button>
      </div>

      {error && (
        <div
          className="rounded-xl px-4 py-3 text-sm text-red-300"
          style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}
        >
          {error}
        </div>
      )}

      {products && products.length === 0 && !editing && (
        <div
          className="rounded-2xl p-10 text-center"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            No products yet. Add one, or generate a bot from a URL to auto-fill these.
          </p>
        </div>
      )}

      <div className="grid gap-3 sm:grid-cols-2">
        {products?.map((p) => (
          <div
            key={p.id}
            className="flex gap-3 rounded-2xl p-3 transition-all"
            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
          >
            {p.image_url ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img src={p.image_url} alt={p.name} className="h-16 w-16 rounded-xl object-cover shrink-0" />
            ) : (
              <div
                className="grid h-16 w-16 place-items-center rounded-xl text-xs shrink-0"
                style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}
              >
                no img
              </div>
            )}
            <div className="min-w-0 flex-1">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-sm font-semibold text-white">{p.name}</span>
                <span className="text-sm font-medium shrink-0" style={{ color: "var(--emerald)" }}>{p.price}</span>
              </div>
              {p.category && (
                <div className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>{p.category}</div>
              )}
              {p.description && (
                <div className="text-xs mt-1 line-clamp-2" style={{ color: "var(--text-secondary)" }}>{p.description}</div>
              )}
              <div className="mt-2 flex gap-3 text-xs">
                <button
                  onClick={() => setEditing(p)}
                  className="font-medium transition-colors hover:underline"
                  style={{ color: "var(--brand)" }}
                >
                  Edit
                </button>
                <button
                  onClick={() => remove(p.id)}
                  className="font-medium transition-colors hover:underline text-red-400"
                >
                  Delete
                </button>
              </div>
            </div>
          </div>
        ))}
      </div>

      {/* Modal */}
      {editing && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center p-4"
          style={{ backgroundColor: "rgba(0,0,0,0.7)" }}
          onClick={() => setEditing(null)}
        >
          <div
            className="w-full max-w-lg space-y-4 rounded-2xl p-6"
            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
            onClick={(e) => e.stopPropagation()}
          >
            <h2 className="text-base font-semibold text-white">
              {editing.id ? "Edit product" : "Add product"}
            </h2>
            <div className="grid grid-cols-2 gap-3">
              <input className={inputCls} style={inputStyle} placeholder="Name *" value={editing.name} onChange={(e) => setEditing({ ...editing, name: e.target.value })} />
              <input className={inputCls} style={inputStyle} placeholder="Price (e.g. ₹1,799)" value={editing.price ?? ""} onChange={(e) => setEditing({ ...editing, price: e.target.value })} />
              <input className={inputCls} style={inputStyle} placeholder="Category" value={editing.category ?? ""} onChange={(e) => setEditing({ ...editing, category: e.target.value })} />
              <input className={inputCls} style={inputStyle} placeholder="Image URL (https)" value={editing.image_url ?? ""} onChange={(e) => setEditing({ ...editing, image_url: e.target.value })} />
              <input className={`${inputCls} col-span-2`} style={inputStyle} placeholder="Buy / product URL" value={editing.buy_url ?? ""} onChange={(e) => setEditing({ ...editing, buy_url: e.target.value })} />
              <textarea
                className={`${inputCls} col-span-2`}
                style={inputStyle}
                rows={2}
                placeholder="Short description (AI uses this to recommend the best-fit item)"
                value={editing.description ?? ""}
                onChange={(e) => setEditing({ ...editing, description: e.target.value })}
              />
            </div>
            <div className="flex justify-end gap-3">
              <button
                onClick={() => setEditing(null)}
                className="rounded-xl px-4 py-2 text-sm font-medium transition-all"
                style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
              >
                Cancel
              </button>
              <button
                onClick={save}
                disabled={!editing.name.trim()}
                className="rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all disabled:opacity-40"
                style={{ backgroundColor: "var(--brand)" }}
              >
                Save
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
