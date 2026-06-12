"use client";

import { useRef, useState } from "react";
import { api } from "@/lib/api";

// ImageUpload — section image picker for the website editor (dark CRM theme).
// Uploads to Supabase Storage via the API and returns a public URL; shows a clear
// error if uploads aren't configured. Used for hero/about section images.
export default function ImageUpload({ value, onChange }: { value?: string; onChange: (url: string) => void }) {
  const ref = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const pick = () => ref.current?.click();
  const onFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    setBusy(true);
    setErr(null);
    try {
      onChange(await api.uploadImage(file));
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-2">
      {value ? (
        <div className="relative overflow-hidden rounded-lg" style={{ border: "1px solid var(--border)" }}>
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={value} alt="" className="h-28 w-full object-cover" />
          <button
            onClick={() => onChange("")}
            className="absolute right-1.5 top-1.5 rounded-md px-2 py-0.5 text-xs font-medium text-white"
            style={{ backgroundColor: "rgba(0,0,0,0.6)" }}
          >
            Remove
          </button>
          <button
            onClick={pick}
            disabled={busy}
            className="absolute bottom-1.5 right-1.5 rounded-md px-2 py-0.5 text-xs font-medium text-white disabled:opacity-50"
            style={{ backgroundColor: "rgba(0,0,0,0.6)" }}
          >
            {busy ? "Uploading…" : "Change"}
          </button>
        </div>
      ) : (
        <button
          onClick={pick}
          disabled={busy}
          className="flex h-20 w-full items-center justify-center rounded-lg text-xs font-medium transition-all disabled:opacity-50"
          style={{ border: "1px dashed var(--border)", color: "var(--text-muted)" }}
        >
          {busy ? "Uploading…" : "⬆ Upload an image"}
        </button>
      )}
      {err && <p className="text-[11px] text-red-400">{err}</p>}
      <input ref={ref} type="file" accept="image/jpeg,image/png,image/webp" onChange={onFile} className="hidden" />
    </div>
  );
}
