"use client";

// The choices on the Notifications card (MOBILE_APP_UI_SPEC §3.6 blocks 3–5): which events
// ping, what the lock screen shows, and quiet hours. Settings, not filters: one card,
// dividers and a description per row.

import { useEffect, useRef, useState } from "react";
import type { NotifyEvent, NotifyPreview, NotifySettings } from "@/lib/api";
import SelectDropdown, { type SelectOption } from "@/components/SelectDropdown";
import { minutesLabel } from "@/components/pwa/when";

export type Editable = Omit<NotifySettings, "updated_at">;
type Change = (patch: Partial<Editable>) => void;

const EVENTS: { key: NotifyEvent; label: string; desc: string }[] = [
  { key: "waiting", label: "A customer is waiting for you", desc: "The bot couldn't answer, they sent a photo or voice note, or they wrote while you'd taken over the chat." },
  { key: "order", label: "New order from a chat", desc: "Someone placed an order on WhatsApp." },
  { key: "hot_lead", label: "Hot lead", desc: "Someone is ready to buy." },
  { key: "complaint", label: "Complaint", desc: "A customer is unhappy." },
  { key: "bot_stopped", label: "Your bot stopped replying", desc: "Messages used up or plan not live. At most once a day." },
  { key: "every_message", label: "Every customer message", desc: "A ping for each new message. Most shops keep this off." },
];

const QUIET_STEP = 30;
const QUIET_SAVE_DELAY_MS = 600;
const QUIET_TIMES: SelectOption<number>[] = Array.from({ length: (24 * 60) / QUIET_STEP }, (_, i) => ({
  value: i * QUIET_STEP,
  label: minutesLabel(i * QUIET_STEP),
}));

const divider = { borderTop: "1px solid var(--border-soft)" };

function SwitchRow({ label, desc, on, onToggle, first }: { label: string; desc: string; on: boolean; onToggle: () => void; first?: boolean }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={on}
      onClick={onToggle}
      className="flex min-h-14 w-full items-center gap-4 rounded-lg py-3 text-left focus-visible:outline-2 focus-visible:outline-offset-2"
      style={first ? undefined : divider}
    >
      <span className="min-w-0 flex-1">
        <span className="block text-sm" style={{ color: "var(--text-primary)" }}>{label}</span>
        <span className="block text-[13px]" style={{ color: "var(--text-secondary)" }}>{desc}</span>
      </span>
      <span
        aria-hidden
        className="relative h-6 w-10 shrink-0 rounded-full transition-colors duration-150 motion-reduce:transition-none"
        style={{ backgroundColor: on ? "var(--switch-on)" : "var(--switch-off)" }}
      >
        <span
          className={`absolute top-0.5 h-5 w-5 rounded-full bg-white shadow transition-transform duration-150 motion-reduce:transition-none ${on ? "translate-x-[18px]" : "translate-x-0.5"}`}
        />
      </span>
    </button>
  );
}

export function EventSwitches({ settings, change, hint }: { settings: NotifySettings; change: Change; hint: boolean }) {
  return (
    <div className="space-y-1 pt-4" style={divider}>
      <p className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>Ping me when</p>
      <div>
        {EVENTS.map((e, i) => (
          <SwitchRow
            key={e.key}
            label={e.label}
            desc={e.desc}
            on={settings[e.key]}
            first={i === 0}
            onToggle={() => change({ [e.key]: !settings[e.key] })}
          />
        ))}
      </div>
      {hint && (
        <p className="pt-1 text-xs" style={{ color: "var(--text-muted)" }}>
          Turn on notifications on this phone to get these pings. They still show under the bell.
        </p>
      )}
    </div>
  );
}

export function PreviewChoice({ value, onChange }: { value: NotifyPreview; onChange: (v: NotifyPreview) => void }) {
  const options: { v: NotifyPreview; label: string; line: string }[] = [
    { v: "full", label: "Name and message", line: "“First line of their message…”" },
    { v: "name_only", label: "Name only", line: "Open the chat to reply." },
  ];
  return (
    <div className="space-y-2 pt-4" style={divider}>
      <p id="notify-preview" className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>On the lock screen</p>
      <div role="radiogroup" aria-labelledby="notify-preview" className="grid grid-cols-1 gap-3 min-[390px]:grid-cols-2">
        {options.map((o) => {
          const sel = value === o.v;
          return (
            <button
              key={o.v}
              type="button"
              role="radio"
              aria-checked={sel}
              onClick={() => !sel && onChange(o.v)}
              className="min-w-0 rounded-xl p-3 text-left space-y-2"
              style={{
                border: sel ? "2px solid var(--brand-text)" : "1px solid var(--border)",
                backgroundColor: sel ? "var(--brand-soft)" : "transparent",
                margin: sel ? 0 : 1,
              }}
            >
              <span className="block text-sm font-medium" style={{ color: "var(--text-primary)" }}>{o.label}</span>
              <span className="block rounded-xl p-2.5" style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border-soft)" }}>
                <span className="flex items-center gap-1.5 text-[11px]" style={{ color: "var(--text-muted)" }}>
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img src="/icons/icon-192.png" alt="" className="h-4 w-4 rounded" />
                  SmartSeller · now
                </span>
                <span className="mt-1 block text-[13px] font-semibold" style={{ color: "var(--text-primary)" }}>Customer name is waiting for you</span>
                <span className="block text-[13px]" style={{ color: "var(--text-secondary)" }}>{o.line}</span>
              </span>
            </button>
          );
        })}
      </div>
      <p className="text-xs" style={{ color: "var(--text-muted)" }}>Choose &ldquo;Name only&rdquo; if others can see your phone.</p>
    </div>
  );
}

export function QuietHours({ settings, change }: { settings: NotifySettings; change: Change }) {
  // Times are held here and saved 600 ms after the last pick (From = To never saves).
  const [start, setStart] = useState(settings.quiet_start);
  const [end, setEnd] = useState(settings.quiet_end);
  useEffect(() => {
    setStart(settings.quiet_start);
    setEnd(settings.quiet_end);
  }, [settings.quiet_start, settings.quiet_end]);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  const pick = (s: number, e: number) => {
    setStart(s);
    setEnd(e);
    clearTimeout(timer.current);
    if (s === e) return;
    timer.current = setTimeout(() => {
      if (s !== settings.quiet_start || e !== settings.quiet_end) change({ quiet_start: s, quiet_end: e });
    }, QUIET_SAVE_DELAY_MS);
  };
  // A server value off the 30-minute grid still shows as itself.
  const withValue = (v: number) =>
    QUIET_TIMES.some((o) => o.value === v) ? QUIET_TIMES : [...QUIET_TIMES, { value: v, label: minutesLabel(v) }].sort((a, b) => a.value - b.value);
  return (
    <div className="space-y-2 pt-4" style={divider}>
      <SwitchRow
        first
        label="Quiet hours"
        desc="No pings at night. One summary when quiet hours end. New orders wait for the summary too."
        on={settings.quiet_enabled}
        onToggle={() => change({ quiet_enabled: !settings.quiet_enabled })}
      />
      {settings.quiet_enabled && (
        <div className="space-y-1.5">
          <div className="flex flex-wrap items-end gap-3">
            <SelectDropdown className="w-[9.5rem]" label="From" value={start} options={withValue(start)} onChange={(v) => pick(v, end)} />
            <SelectDropdown className="w-[9.5rem]" label="To" value={end} options={withValue(end)} onChange={(v) => pick(start, v)} />
          </div>
          {start === end ? (
            <p role="alert" className="text-[13px]" style={{ color: "var(--danger)" }}>Pick two different times.</p>
          ) : (
            <p className="text-xs" style={{ color: "var(--text-muted)" }}>India time (IST).</p>
          )}
        </div>
      )}
    </div>
  );
}
