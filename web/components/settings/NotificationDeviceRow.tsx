"use client";

// One of the owner's other devices on the Notifications card: when it was added, its last
// ping or when it stopped, and Remove (asked inline).

import { useState } from "react";
import { notifyApi, type ApiError, type NotifyDevice } from "@/lib/api";
import { dayMonth } from "@/lib/pets/format";
import { pingWhen } from "@/components/pwa/when";

const divider = { borderTop: "1px solid var(--border-soft)" };

export default function NotificationDeviceRow({ device, onRemoved }: { device: NotifyDevice; onRemoved: () => void }) {
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const meta = device.disabled_at
    ? `Stopped ${dayMonth(device.disabled_at)}. Turn on again on that device.`
    : `Added ${dayMonth(device.created_at)} · ${device.last_success_at ? `Last ping ${pingWhen(device.last_success_at)}` : "No ping yet"}`;
  const remove = async () => {
    setBusy(true);
    setError(false);
    try {
      await notifyApi.removeDevice(device.id);
      onRemoved();
    } catch (e) {
      // Already gone (404) is the outcome the owner wanted.
      if ((e as ApiError).status === 404) onRemoved();
      else setError(true);
    } finally {
      setBusy(false);
    }
  };
  return (
    <li className="py-3" style={divider}>
      <div className="flex items-center gap-3">
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm" style={{ color: "var(--text-primary)" }}>{device.device_label || "This device"}</p>
          <p className="text-xs" style={{ color: device.disabled_at ? "var(--warn)" : "var(--text-muted)" }}>{meta}</p>
        </div>
        {!confirm && (
          <button type="button" className="btn btn-ghost btn-sm min-h-11" style={{ color: "var(--danger)" }} onClick={() => setConfirm(true)}>
            Remove
          </button>
        )}
      </div>
      {confirm && (
        <div className="mt-2 flex flex-wrap items-center gap-2">
          <p className="mr-auto text-[13px]" style={{ color: "var(--text-secondary)" }}>Remove this device? It stops getting pings.</p>
          <button type="button" className="btn btn-ghost btn-sm min-h-11" onClick={() => setConfirm(false)} disabled={busy}>Cancel</button>
          <button type="button" className="btn btn-danger btn-sm min-h-11" onClick={remove} disabled={busy} aria-busy={busy}>
            {busy ? "Removing…" : "Remove"}
          </button>
        </div>
      )}
      {error && <p className="mt-1 text-[13px]" style={{ color: "var(--danger)" }}>Couldn&apos;t remove this device. Try again.</p>}
    </li>
  );
}
