"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import { api, type Product } from "@/lib/api";

const inputCls =
  "w-full rounded-lg border border-neutral-300 px-3 py-2 text-sm focus:border-[#25D366] focus:outline-none";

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
      <div className="flex items-center justify-between">
        <Link href="/" className="text-sm text-neutral-500 hover:underline">
          ← Back to dashboard
        </Link>
        <h1 className="text-lg font-semibold">Products &amp; Services</h1>
        <button
          onClick={() => setEditing(blank())}
          className="rounded-lg bg-[#25D366] px-3 py-1.5 text-sm font-medium text-white hover:bg-[#1ebe5b]"
        >
          + Add
        </button>
      </div>

      <p className="text-sm text-neutral-500">
        These are the catalogue the bot shows (exact prices &amp; photos). The AI sends them
        as a tappable list or product cards — it never invents prices.
      </p>

      {error && (
        <div className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
          {error}
        </div>
      )}

      {products && products.length === 0 && !editing && (
        <p className="text-sm text-neutral-500">No products yet. Add one, or generate a bot from a URL to auto-fill these.</p>
      )}

      <div className="grid gap-3 sm:grid-cols-2">
        {products?.map((p) => (
          <div key={p.id} className="flex gap-3 rounded-xl border border-neutral-200 bg-white p-3">
            {p.image_url ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img src={p.image_url} alt={p.name} className="h-16 w-16 rounded object-cover" />
            ) : (
              <div className="grid h-16 w-16 place-items-center rounded bg-neutral-100 text-xs text-neutral-400">
                no image
              </div>
            )}
            <div className="min-w-0 flex-1">
              <div className="flex items-center justify-between">
                <span className="truncate font-medium">{p.name}</span>
                <span className="text-sm text-[#1ebe5b]">{p.price}</span>
              </div>
              {p.category && <div className="text-xs text-neutral-400">{p.category}</div>}
              <div className="mt-2 flex gap-3 text-xs">
                <button onClick={() => setEditing(p)} className="text-[#25D366] hover:underline">Edit</button>
                <button onClick={() => remove(p.id)} className="text-red-500 hover:underline">Delete</button>
              </div>
            </div>
          </div>
        ))}
      </div>

      {editing && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4" onClick={() => setEditing(null)}>
          <div className="w-full max-w-lg space-y-3 rounded-2xl bg-white p-5" onClick={(e) => e.stopPropagation()}>
            <h2 className="font-semibold">{editing.id ? "Edit product" : "Add product"}</h2>
            <div className="grid grid-cols-2 gap-3">
              <input className={inputCls} placeholder="Name" value={editing.name} onChange={(e) => setEditing({ ...editing, name: e.target.value })} />
              <input className={inputCls} placeholder="Price (e.g. ₹1,799)" value={editing.price ?? ""} onChange={(e) => setEditing({ ...editing, price: e.target.value })} />
              <input className={inputCls} placeholder="Category" value={editing.category ?? ""} onChange={(e) => setEditing({ ...editing, category: e.target.value })} />
              <input className={inputCls} placeholder="Image URL (https)" value={editing.image_url ?? ""} onChange={(e) => setEditing({ ...editing, image_url: e.target.value })} />
              <input className={`${inputCls} col-span-2`} placeholder="Buy / product URL" value={editing.buy_url ?? ""} onChange={(e) => setEditing({ ...editing, buy_url: e.target.value })} />
              <textarea className={`${inputCls} col-span-2`} rows={2} placeholder="Short description" value={editing.description ?? ""} onChange={(e) => setEditing({ ...editing, description: e.target.value })} />
            </div>
            <div className="flex justify-end gap-2">
              <button onClick={() => setEditing(null)} className="rounded-lg border border-neutral-300 px-4 py-2 text-sm">Cancel</button>
              <button onClick={save} disabled={!editing.name.trim()} className="rounded-lg bg-[#25D366] px-4 py-2 text-sm font-medium text-white disabled:opacity-50">Save</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
