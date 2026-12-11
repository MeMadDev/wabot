"use client";

import { useState } from "react";
import { api, type AdminUser } from "@/lib/api";
import { refreshAdminBusinesses } from "@/lib/adminSearch";
import { ADMIN_BUTTON, ADMIN_INPUT_STYLE, Card, CardTitle, StatusLine, type Msg } from "../adminUi";

/** Admin-only notes about a business (never shown to the owner). */
export default function NotesCard({ user, onSaved }: { user: AdminUser; onSaved: (u: AdminUser) => void }) {
  const [notes, setNotes] = useState(user.notes || "");
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<Msg | null>(null);
  const save = async () => {
    setBusy(true);
    setMsg(null);
    try {
      // Same endpoint as the legacy plan field: send the current plan unchanged.
      await api.adminUpdatePlan(user.id, user.plan, notes);
      refreshAdminBusinesses();
      onSaved({ ...user, notes });
      setMsg({ ok: true, text: "Notes saved." });
    } catch (e) {
      setMsg({ ok: false, text: `${(e as Error).message || "Couldn't reach the server"}. Notes not saved.` });
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card className="space-y-3">
      <CardTitle aside={<span className="text-xs" style={{ color: "var(--text-muted)" }}>Only admins see these</span>}>Admin notes</CardTitle>
      <label className="sr-only" htmlFor="admin-notes">Admin notes</label>
      <textarea
        id="admin-notes"
        className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none"
        style={ADMIN_INPUT_STYLE}
        rows={3}
        value={notes}
        onChange={(e) => {
          setNotes(e.target.value);
          setMsg(null);
        }}
        placeholder="Internal notes about this business (not shown to the owner)…"
      />
      <div className="flex flex-wrap items-center gap-3">
        <button
          type="button"
          onClick={() => void save()}
          disabled={busy || notes === (user.notes || "")}
          className={`${ADMIN_BUTTON} text-white disabled:opacity-40 disabled:cursor-not-allowed`}
          style={{ backgroundColor: "var(--brand)" }}
        >
          {busy ? "Saving…" : "Save notes"}
        </button>
        <StatusLine msg={msg} />
      </div>
    </Card>
  );
}
