"use client";

import { useCallback, useEffect, useState } from "react";
import { api, type AdminNotificationRow, type AdminNotifications, type ApiError, type NotifyDevice, type NotifySettings } from "@/lib/api";
import StatusBadge, { type StatusTone } from "@/components/StatusBadge";
import { minutesLabel } from "@/components/pwa/when";
import { dateTimeIST, dayMonth } from "@/lib/pets/format";
import { EVENT_LABEL, MAX_FAILURES, NOTIFY_EVENTS } from "@/lib/notify";
import { ActionButton, Card, CardTitle, ConfirmRow, LoadError, Skeleton, StatusLine, type Msg } from "./adminUi";

// Admin: the owner's push notifications (MOBILE_APP_UI_SPEC §6). The operator reads the
// owner's settings, devices and the last 20 outcomes (never a name, number or message text),
// sends a test ping and removes every device (a lost phone). Settings stay the owner's.

const eventLabel = (e: string) => EVENT_LABEL[e] ?? e.replace(/_/g, " ");

/** notifications.suppressed_reason (internal/notify/store.go) → what the admin reads. */
const HELD: Record<string, { label: string; tone: StatusTone }> = {
  quiet: { label: "Held: quiet hours", tone: "info" },
  throttled: { label: "Held: too many at once", tone: "info" },
  disabled: { label: "Off in settings", tone: "muted" },
  no_device: { label: "No device", tone: "warn" },
  failed: { label: "Failed", tone: "danger" },
};

function result(r: AdminNotificationRow): { label: string; tone: StatusTone } {
  if (r.pushed_at) return { label: "Pinged", tone: "success" };
  return (r.suppressed_reason && HELD[r.suppressed_reason]) || { label: "Not sent", tone: "muted" };
}

function deviceStatus(d: NotifyDevice): { label: string; tone: StatusTone } {
  if (!d.disabled_at) return { label: "Working", tone: "success" };
  const why = d.fail_count >= MAX_FAILURES ? `failed ${d.fail_count} times` : "expired";
  return { label: `Stopped ${dayMonth(d.disabled_at)} · ${why}`, tone: "warn" };
}

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;
const latest = (xs: (string | null | undefined)[]) =>
  xs.reduce<string | null>((a, x) => (x && (!a || Date.parse(x) > Date.parse(a)) ? x : a), null);

/** A settings row the owner never saved comes back with a zero time. */
const neverSaved = (s: NotifySettings) => !s.updated_at || new Date(s.updated_at).getUTCFullYear() < 2000;

function pingsOn(s: NotifySettings): string {
  const on = NOTIFY_EVENTS.filter((e) => s[e.key]).map((e) => e.short);
  return on.length ? on.join(", ") : "None";
}

export default function NotificationsCard({ workspaceId, ownerEmail }: { workspaceId: string; ownerEmail: string }) {
  const [data, setData] = useState<AdminNotifications | null>(null);
  const [load, setLoad] = useState<"loading" | "error" | "unavailable" | "ok">("loading");
  const [busy, setBusy] = useState<"test" | "remove" | null>(null);
  const [confirm, setConfirm] = useState(false);
  const [msg, setMsg] = useState<Msg | null>(null);

  /** `quiet` keeps the card on screen while it refreshes after an action. */
  const fetchCard = useCallback(
    async (quiet = false) => {
      if (!quiet) setLoad("loading");
      try {
        setData(await api.adminWorkspaceNotifications(workspaceId));
        setLoad("ok");
      } catch (e) {
        if (!quiet) setLoad((e as ApiError).status === 503 ? "unavailable" : "error");
      }
    },
    [workspaceId],
  );

  useEffect(() => {
    void fetchCard();
  }, [fetchCard]);

  if (load === "loading") {
    return (
      <Card className="space-y-4">
        <CardTitle>Notifications</CardTitle>
        <Skeleton rows={3} />
      </Card>
    );
  }
  if (load === "error") return <LoadError text="Couldn't load notifications for this workspace." onRetry={() => void fetchCard()} />;
  if (load === "unavailable" || !data) {
    return (
      <Card className="space-y-2">
        <CardTitle aside={<StatusBadge tone="muted">Not available</StatusBadge>}>Notifications</CardTitle>
        <p className="text-sm" style={{ color: "var(--text-secondary)" }}>Notifications are not available yet on this server.</p>
      </Card>
    );
  }

  const devices = data.devices;
  const working = devices.filter((d) => !d.disabled_at).length;
  const stopped = devices.length - working;
  const status: { label: string; tone: StatusTone } = !data.enabled
    ? { label: "Off platform-wide", tone: "danger" }
    : working > 0
      ? { label: `On · ${plural(working, "device")}`, tone: "success" }
      : devices.length > 0
        ? { label: "Stopped", tone: "warn" }
        : { label: "Not set up", tone: "muted" };
  const lastDelivered = latest([...devices.map((d) => d.last_success_at), ...data.recent.map((r) => r.pushed_at)]);
  const failedRecent = data.recent.filter((r) => !r.pushed_at && r.suppressed_reason === "failed").length;
  const s = data.settings;
  const counts = Object.entries(data.recent_counts)
    .sort((a, b) => b[1] - a[1])
    .map(([e, n]) => `${n} ${eventLabel(e)}`)
    .join(" · ");

  const sendTest = async () => {
    setBusy("test");
    setMsg(null);
    try {
      const r = await api.adminSendTestNotification(workspaceId);
      setMsg(
        r.sent >= working
          ? { ok: true, text: `Sent to ${plural(r.sent, "device")}.` }
          : { ok: true, text: `Sent to ${r.sent} of ${working} devices. The others failed; see their status below.` },
      );
    } catch (e) {
      const err = e as ApiError;
      setMsg({
        ok: false,
        text:
          err.status === 429
            ? "Too many test pings. Try again in a minute."
            : err.status === 503
              ? "Notifications are not available yet."
              : err.status === 422 && working === 0
                ? "No device to send to. The owner hasn't turned on notifications."
                : `Couldn't send: ${err.message}.`,
      });
    } finally {
      setBusy(null);
      void fetchCard(true);
    }
  };

  const removeAll = async () => {
    setConfirm(false);
    setBusy("remove");
    setMsg(null);
    try {
      const r = await api.adminRemoveNotificationDevices(workspaceId);
      setMsg({ ok: true, text: `Removed ${plural(r.removed, "device")}.` });
      await fetchCard(true);
    } catch (e) {
      setMsg({ ok: false, text: `Couldn't remove the devices: ${(e as Error).message}.` });
    } finally {
      setBusy(null);
    }
  };

  return (
    <Card className="space-y-4">
      <CardTitle aside={<StatusBadge tone={status.tone}>{status.label}</StatusBadge>}>Notifications</CardTitle>

      {!data.enabled && (
        <p role="alert" className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "var(--warn-soft)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
          Notifications are switched off for everyone (NOTIFY_ENABLED is off on Render). Nothing is sent to any device.
        </p>
      )}

      <dl className="grid grid-cols-1 gap-x-6 gap-y-3 sm:grid-cols-2">
        <Fact term="Devices" value={devices.length ? [working && `${working} working`, stopped && `${stopped} stopped`].filter(Boolean).join(" · ") : "None"} />
        <Fact term="Last ping delivered" value={lastDelivered ? `${dateTimeIST(lastDelivered)} IST` : "Never"} />
        <Fact term="Failed (recent pings)" value={String(failedRecent)} />
        <Fact term="Unread in the bell" value={String(data.unread)} />
        <Fact term={neverSaved(s) ? "Pings on (default settings)" : "Pings on"} value={pingsOn(s)} />
        <Fact term="Lock screen" value={s.preview === "name_only" ? "Name only" : "Name and message"} />
        <Fact term="Quiet hours" value={s.quiet_enabled ? `${minutesLabel(s.quiet_start)} – ${minutesLabel(s.quiet_end)} IST` : "Off"} />
      </dl>

      <section className="space-y-2" aria-labelledby="notify-devices">
        <h3 id="notify-devices" className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>Devices</h3>
        {devices.length === 0 ? (
          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>This owner hasn&apos;t turned on notifications on any device.</p>
        ) : (
          <Rows
            head={["Device", "Added", "Last delivered", "Failures", "Status"]}
            rows={devices.map((d) => {
              const st = deviceStatus(d);
              return {
                key: d.id,
                cells: [
                  <span key="l" className="block min-w-0">
                    <span className="block max-w-[16rem] truncate font-medium" style={{ color: "var(--text-primary)" }}>{d.device_label || "Unknown device"}</span>
                    <span className="block text-xs" style={{ color: "var(--text-muted)" }}>{d.channel === "webpush" ? "Web push" : d.channel}</span>
                  </span>,
                  dayMonth(d.created_at),
                  d.last_success_at ? dateTimeIST(d.last_success_at) : "Never",
                  String(d.fail_count),
                  <StatusBadge key="s" tone={st.tone}>{st.label}</StatusBadge>,
                ],
              };
            })}
          />
        )}
      </section>

      <section className="space-y-2" aria-labelledby="notify-recent">
        <h3 id="notify-recent" className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>
          Recent pings{data.recent.length ? ` (last ${data.recent.length})` : ""}
        </h3>
        {data.recent.length === 0 ? (
          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>Nothing yet.</p>
        ) : (
          <>
            <p className="text-xs" style={{ color: "var(--text-secondary)" }}>{counts}</p>
            <Rows
              head={["Time", "Event", "Result"]}
              compact
              rows={data.recent.map((r, i) => {
                const res = result(r);
                return {
                  key: `${r.created_at}-${i}`,
                  cells: [dateTimeIST(r.created_at), eventLabel(r.event), <StatusBadge key="r" tone={res.tone}>{res.label}</StatusBadge>],
                };
              })}
            />
          </>
        )}
      </section>

      <div className="space-y-2">
        <div className="flex flex-wrap gap-2">
          <ActionButton
            label="Send a test to the owner's phones"
            busyLabel="Sending…"
            tone="info"
            busy={busy === "test"}
            disabled={!data.enabled || busy !== null}
            onClick={() => void sendTest()}
          />
          <ActionButton
            label="Remove all devices…"
            busyLabel="Removing…"
            tone="danger"
            busy={busy === "remove"}
            disabled={devices.length === 0 || busy !== null || confirm}
            onClick={() => {
              setMsg(null);
              setConfirm(true);
            }}
          />
        </div>
        {confirm && (
          <ConfirmRow
            text={`Remove all ${plural(devices.length, "device")} for ${ownerEmail}? Their phones stop getting pings until the owner turns notifications on again on each one, in Settings. Their settings and notification list are kept. Use it for a lost or sold phone.`}
            confirmLabel={`Remove ${plural(devices.length, "device")}`}
            onConfirm={() => void removeAll()}
            onCancel={() => setConfirm(false)}
          />
        )}
        <StatusLine msg={msg} />
      </div>
    </Card>
  );
}

function Fact({ term, value }: { term: string; value: string }) {
  return (
    <div className="min-w-0">
      <dt className="text-xs" style={{ color: "var(--text-muted)" }}>{term}</dt>
      <dd className="text-sm break-words" style={{ color: "var(--text-primary)" }}>{value}</dd>
    </div>
  );
}

type Cell = React.ReactNode;

/** A table from 640 px. Below it each row is a stacked card with its labels, or with
 *  `compact` ([time, title, badge]) one line: title over time, badge on the right. */
function Rows({ head, rows, compact = false }: { head: string[]; rows: { key: string; cells: Cell[] }[]; compact?: boolean }) {
  return (
    <>
      <table className="hidden w-full text-sm sm:table">
        <thead>
          <tr>
            {head.map((h) => (
              <th key={h} scope="col" className="pb-2 pr-3 text-left text-xs font-medium" style={{ color: "var(--text-muted)" }}>{h}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.key} style={{ borderTop: "1px solid var(--border)" }}>
              {r.cells.map((c, i) => (
                <td key={i} className="py-2 pr-3 align-middle" style={{ color: "var(--text-secondary)" }}>{c}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      {compact ? (
        <ul className="grid grid-cols-1 sm:hidden">
          {rows.map((r) => (
            <li key={r.key} className="flex min-w-0 items-center justify-between gap-3 py-2" style={{ borderTop: "1px solid var(--border)" }}>
              <span className="min-w-0">
                <span className="block text-sm" style={{ color: "var(--text-primary)" }}>{r.cells[1]}</span>
                <span className="block text-xs" style={{ color: "var(--text-muted)" }}>{r.cells[0]}</span>
              </span>
              {r.cells[2]}
            </li>
          ))}
        </ul>
      ) : (
        <ul className="grid grid-cols-1 gap-2 sm:hidden">
          {rows.map((r) => (
            <li key={r.key} className="min-w-0 rounded-xl px-3 py-2.5" style={{ border: "1px solid var(--border)" }}>
              <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 text-sm">
                {r.cells.map((c, i) => (
                  <div key={i} className="contents">
                    <dt className="text-xs leading-5" style={{ color: "var(--text-muted)" }}>{head[i]}</dt>
                    <dd className="min-w-0" style={{ color: "var(--text-secondary)" }}>{c}</dd>
                  </div>
                ))}
              </dl>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
