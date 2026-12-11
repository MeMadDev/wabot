"use client";

import { useState } from "react";
import { api } from "@/lib/api";
import { refreshAdminBusinesses } from "@/lib/adminSearch";
import { ADMIN_INPUT_STYLE, StatusLine, type Msg } from "../adminUi";

/** Reset a workspace to scratch; asks for the owner's email first. */
export default function DangerZone({ email, workspaceId, onReset }: { email: string; workspaceId: string; onReset: () => void }) {
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<Msg | null>(null);
  const reset = async () => {
    setBusy(true);
    setMsg(null);
    try {
      await api.adminResetWorkspace(workspaceId);
      refreshAdminBusinesses();
      setText("");
      setMsg({ ok: true, text: "Workspace content reset — the owner starts from scratch." });
      onReset();
    } catch (e) {
      setMsg({ ok: false, text: (e as Error).message });
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="rounded-2xl p-5 space-y-4" style={{ backgroundColor: "var(--danger-soft)", border: "1px solid var(--danger-border)" }}>
      <h2 className="text-sm font-semibold" style={{ color: "var(--danger)" }}>Danger zone — reset workspace</h2>
      <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
        Permanently deletes this workspace&apos;s <strong>bots, products, website, orders, customers,
        reviews and payment connection</strong> so the owner can start from scratch. Keeps their{" "}
        <strong>login, subscription and billing history</strong>. This cannot be undone.
      </p>
      <div>
        <label htmlFor="reset-confirm" className="block text-xs font-semibold uppercase tracking-wider mb-1.5" style={{ color: "var(--text-muted)" }}>
          Type the owner&apos;s email to confirm: <span className="font-mono break-all normal-case" style={{ color: "var(--text-secondary)" }}>{email}</span>
        </label>
        <input
          id="reset-confirm"
          value={text}
          onChange={(e) => setText(e.target.value)}
          placeholder={email}
          autoComplete="off"
          className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none"
          style={ADMIN_INPUT_STYLE}
        />
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <button
          type="button"
          onClick={() => void reset()}
          disabled={busy || text.trim() !== email}
          className="min-h-11 rounded-xl px-4 text-sm font-semibold text-white disabled:opacity-40"
          style={{ backgroundColor: "var(--danger)" }}
        >
          {busy ? "Resetting…" : "Reset workspace to scratch"}
        </button>
        <StatusLine msg={msg} />
      </div>
    </section>
  );
}
