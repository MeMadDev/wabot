"use client";

import StatusBadge from "@/components/StatusBadge";
import { agoLabel, ATTENTION_GROUPS, type AttentionRow } from "../AttentionList";
import { ADMIN_BUTTON, Card, CardTitle, LoadError } from "../adminUi";

const n = (v: number) => v.toLocaleString("en-IN");

/** This shop's rows from the attention list; shown only when one applies (§3.4) or the read failed. */
export default function AttentionCard({
  rows,
  failed,
  onRetry,
  onOpen,
}: {
  rows: AttentionRow[];
  failed: boolean;
  onRetry: () => void;
  onOpen: (r: AttentionRow) => void;
}) {
  if (failed) return <LoadError text="Couldn't load what this shop needs from you." onRetry={onRetry} />;
  if (rows.length === 0) return null;
  return (
    <Card className="space-y-3">
      <CardTitle aside={<span className="text-xs" style={{ color: "var(--text-muted)" }}>{rows.length} {rows.length === 1 ? "item" : "items"}</span>}>
        Needs attention
      </CardTitle>
      <ul className="space-y-2">
        {rows.map((r) => {
          const g = ATTENTION_GROUPS.find((x) => x.id === r.group) ?? ATTENTION_GROUPS[2];
          const label = r.action.kind === "start_trial" ? "Review request" : r.action.kind === "add_messages" ? `Add ${n(r.action.messages)} messages` : r.action.label;
          return (
            <li
              key={r.key}
              className="flex flex-col gap-2 rounded-xl px-4 py-3 sm:flex-row sm:items-center"
              style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
            >
              <div className="flex min-w-0 flex-1 items-start gap-2">
                <StatusBadge tone={g.tone} className="mt-0.5">{g.label}</StatusBadge>
                <div className="min-w-0">
                  <p className="text-sm" style={{ color: "var(--text-primary)" }}>{r.detail}</p>
                  {(r.quote || r.at) && (
                    <p className="truncate text-xs" title={r.quote} style={{ color: "var(--text-muted)" }}>
                      {[r.quote && `\u201c${r.quote}\u201d`, agoLabel(r.at)].filter(Boolean).join(" · ")}
                    </p>
                  )}
                </div>
              </div>
              <button
                type="button"
                onClick={() => onOpen(r)}
                className={`${ADMIN_BUTTON} w-full sm:w-auto`}
                style={{ backgroundColor: "var(--brand-soft)", color: "var(--text-primary)" }}
              >
                {label}
              </button>
            </li>
          );
        })}
      </ul>
    </Card>
  );
}
