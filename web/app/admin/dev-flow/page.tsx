"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, type Development } from "@/lib/api";
import { devStatus } from "./meta";

function StatusChip({ status }: { status: Development["status"] }) {
  const s = devStatus(status);
  return (
    <span
      className="inline-flex items-center rounded-full px-2.5 py-0.5 text-[11px] font-semibold"
      style={{ backgroundColor: `${s.color}1f`, color: s.color }}
    >
      {s.label}
    </span>
  );
}

export default function DevFlowList() {
  const [devs, setDevs] = useState<Development[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .listDevelopments()
      .then((r) => {
        setDevs(r.developments ?? []);
        setLoading(false);
      })
      .catch((e) => {
        setError(e instanceof Error ? e.message : "Failed to load developments");
        setLoading(false);
      });
  }, []);

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto space-y-6 animate-fade-up">
      {/* Header */}
      <div>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>
          Dev Flow
        </h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          {loading
            ? "Loading…"
            : `${devs.length} development${devs.length === 1 ? "" : "s"} — agent ticket hand-offs across Scope → Build → Review`}
        </p>
      </div>

      {error && (
        <div
          className="rounded-xl px-4 py-3 text-sm"
          style={{
            backgroundColor: "rgba(248,113,113,0.08)",
            border: "1px solid rgba(248,113,113,0.2)",
            color: "#f87171",
          }}
        >
          {error}
        </div>
      )}

      {loading ? (
        <p className="text-sm py-8 text-center" style={{ color: "var(--text-muted)" }}>
          Loading developments…
        </p>
      ) : devs.length === 0 ? (
        // Empty state with guidance
        <div
          className="rounded-2xl p-8 sm:p-10 text-center"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <div className="mb-3 text-4xl">🧩</div>
          <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>
            No developments yet
          </h2>
          <p className="mt-2 text-sm max-w-md mx-auto" style={{ color: "var(--text-muted)" }}>
            Developments appear here when an agent dev session opens one with{" "}
            <code
              className="rounded px-1.5 py-0.5 text-[12px] font-mono"
              style={{ backgroundColor: "var(--bg-app)", color: "var(--text-secondary)" }}
            >
              cmd/ticket dev new
            </code>
            . Each one shows the ticket hand-offs between agents.
          </p>
        </div>
      ) : (
        <div className="space-y-3">
          {devs.map((d) => {
            const count = d.tickets?.length;
            return (
              <Link
                key={d.id}
                href={`/admin/dev-flow/${d.id}`}
                className="block rounded-2xl p-4 sm:p-5 transition-colors hover:opacity-90"
                style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
              >
                <div className="flex items-start justify-between gap-3 flex-wrap">
                  <div className="min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>
                        {d.title}
                      </h2>
                      <StatusChip status={d.status} />
                    </div>
                    {d.description && (
                      <p className="text-sm mt-1.5 line-clamp-2" style={{ color: "var(--text-muted)" }}>
                        {d.description}
                      </p>
                    )}
                    <p className="text-[11px] font-mono mt-1.5" style={{ color: "var(--text-muted)" }}>
                      {d.slug}
                    </p>
                  </div>
                  <div className="flex items-center gap-3 shrink-0">
                    {typeof count === "number" && (
                      <span className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>
                        {count} ticket{count === 1 ? "" : "s"}
                      </span>
                    )}
                    <span style={{ color: "var(--text-muted)" }}>→</span>
                  </div>
                </div>
              </Link>
            );
          })}
        </div>
      )}
    </div>
  );
}
