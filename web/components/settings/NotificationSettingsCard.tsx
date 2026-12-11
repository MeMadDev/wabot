"use client";

// Settings → Notifications (MOBILE_APP_UI_SPEC §3.6, MOBILE_APP_PLAN §3). This phone,
// the owner's other devices, which events ping, the lock-screen preview, quiet hours,
// a test ping and reset. Every choice saves on change (PUT /api/notifications/settings).

import { useCallback, useEffect, useRef, useState, type Dispatch, type SetStateAction } from "react";
import Alert from "@/components/Alert";
import { notifyApi, type ApiError, type NotifySettings, type NotifySettingsPatch, type NotifySettingsView } from "@/lib/api";
import PhoneRow from "@/components/pwa/PhoneRow";
import { usePushState, type PushInfo } from "@/components/pwa/usePushState";
import { forgetStoredDevice, storedDevice } from "@/components/pwa/pushClient";
import DeviceRow from "./NotificationDeviceRow";
import { EventSwitches, PreviewChoice, QuietHours, type Editable } from "./NotificationPrefs";
import TestAndReset from "./NotificationTestReset";

/** Deep link: /settings#notifications. */
export const NOTIFICATIONS_ANCHOR = "notifications";

const SAVED_SHOWN_MS = 2000;
const SAVE_ERROR = "Couldn't save that change, so we put it back. Try again.";

type SetView = Dispatch<SetStateAction<NotifySettingsView | null>>;

const cardStyle = { backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" };
const dividerStyle = { borderTop: "1px solid var(--border-soft)" };

export default function NotificationSettingsCard() {
  const [view, setView] = useState<NotifySettingsView | null>(null);
  const [loadError, setLoadError] = useState(false);
  const [unavailable, setUnavailable] = useState(false);
  const push = usePushState(view, unavailable);

  const load = useCallback(() => {
    setLoadError(false);
    notifyApi
      .settings()
      .then((v) => {
        setView(v);
        setUnavailable(!v.enabled);
      })
      .catch((e: ApiError) => {
        if (e.status === 503) setUnavailable(true);
        else setLoadError(true);
      });
  }, []);
  useEffect(load, [load]);

  // Arriving on /settings#notifications (bell footer, a test ping's tap): bring the card into view.
  const ref = useRef<HTMLElement>(null);
  useEffect(() => {
    if (window.location.hash === `#${NOTIFICATIONS_ANCHOR}`) ref.current?.scrollIntoView({ block: "start" });
  }, [view, unavailable]);

  return (
    <section ref={ref} id={NOTIFICATIONS_ANCHOR} className="scroll-mt-20 rounded-2xl p-4 sm:p-5 space-y-5" style={cardStyle}>
      {loadError ? (
        <>
          <Header saving={null} />
          <Alert variant="error" size="sm">Couldn&apos;t load your notification settings.</Alert>
          <button type="button" className="btn btn-secondary sm:min-h-11" onClick={load}>Try again</button>
        </>
      ) : unavailable && !view ? (
        // Switched off and nothing to show: one calm line.
        <>
          <Header saving={null} />
          <PhoneRow view={null} push={push} onChanged={load} />
        </>
      ) : !view ? (
        <>
          <Header saving={null} />
          <div className="space-y-3" aria-label="Loading">
            {["w-[70%]", "w-[55%]", "w-[80%]", "w-[40%]"].map((w) => (
              <div key={w} className={`skeleton-line h-4 ${w}`} />
            ))}
          </div>
        </>
      ) : (
        <Loaded view={view} setView={setView} reload={load} push={push} />
      )}
    </section>
  );
}

function Header({ saving }: { saving: "saving" | "saved" | null }) {
  return (
    <div className="space-y-1">
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Notifications</h2>
        {saving && (
          <span role="status" className="text-xs" style={{ color: saving === "saved" ? "var(--success)" : "var(--text-muted)" }}>
            {saving === "saved" ? "Saved" : "Saving…"}
          </span>
        )}
      </div>
      <p className="text-[13px]" style={{ color: "var(--text-secondary)" }}>
        SmartSeller pings you when a customer needs you. Your bot keeps replying either way.
      </p>
    </div>
  );
}

function Loaded({ view, setView, reload, push }: { view: NotifySettingsView; setView: SetView; reload: () => void; push: PushInfo }) {
  const [saving, setSaving] = useState<"saving" | "saved" | null>(null);
  const [saveError, setSaveError] = useState(false);
  const seq = useRef(0);
  const savedTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(savedTimer.current), []);

  const withSettings = useCallback(
    (f: (s: NotifySettings) => NotifySettings) => setView((v) => (v ? { ...v, settings: f(v.settings) } : v)),
    [setView],
  );

  /**
   * One PUT. Only the newest save's answer is applied (an older one landing late cannot
   * undo a newer choice). On failure only this patch's keys go back, and only where the
   * owner has not changed them again since.
   */
  const save = useCallback(
    async (patch: NotifySettingsPatch, before: Partial<Editable> | null) => {
      const mine = ++seq.current;
      setSaving("saving");
      setSaveError(false);
      try {
        const next = await notifyApi.saveSettings(patch);
        if (mine !== seq.current) return;
        withSettings(() => next);
        setSaving("saved");
        clearTimeout(savedTimer.current);
        savedTimer.current = setTimeout(() => setSaving(null), SAVED_SHOWN_MS);
      } catch {
        if (before) {
          withSettings((cur) => {
            const back = { ...cur };
            for (const k of Object.keys(before) as (keyof Editable)[]) {
              if (cur[k] === (patch as Partial<Editable>)[k]) (back as Record<string, unknown>)[k] = before[k];
            }
            return back;
          });
        }
        if (mine === seq.current) setSaving(null);
        setSaveError(true);
      }
    },
    [withSettings],
  );

  const change = (patch: Partial<Editable>) => {
    const before = Object.fromEntries(Object.keys(patch).map((k) => [k, view.settings[k as keyof Editable]])) as Partial<Editable>;
    withSettings((cur) => ({ ...cur, ...patch }));
    void save(patch, before);
  };

  const thisId = push.device?.id ?? storedDevice()?.id;
  const others = view.devices.filter((d) => !push.device || d.id !== thisId);
  const anyLive = view.devices.some((d) => !d.disabled_at);
  const s = view.settings;

  return (
    <>
      <Header saving={saving} />
      {saveError && <Alert variant="error" size="sm">{SAVE_ERROR}</Alert>}

      <PhoneRow view={view} push={push} onChanged={reload} />

      {others.length > 0 && (
        <div className="space-y-1 pt-4" style={dividerStyle}>
          <p className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>{push.device ? "Other devices" : "Devices"}</p>
          <ul>
            {others.map((d) => (
              <DeviceRow
                key={d.id}
                device={d}
                onRemoved={() => {
                  forgetStoredDevice(d.id);
                  reload();
                  push.refresh();
                }}
              />
            ))}
          </ul>
        </div>
      )}

      <EventSwitches settings={s} change={change} hint={!anyLive && view.enabled} />
      <PreviewChoice value={s.preview} onChange={(preview) => change({ preview })} />
      <QuietHours settings={s} change={change} />
      <TestAndReset
        canTest={view.enabled}
        onReset={() => save({ reset: true }, null)}
        onTested={() => {
          reload();
          push.refresh();
        }}
      />
    </>
  );
}
