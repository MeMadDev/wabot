// Meera — our recurring small-business-owner persona, drawn as a flat on-brand SVG
// (no external assets, scales crisply, perfectly purple). She appears "overwhelmed"
// in the Problem section and "thriving" in the closing CTA, so her struggle → growth
// story threads the page without a dedicated section.

type Mood = "overwhelmed" | "thriving";

export default function Meera({ mood = "overwhelmed", className = "" }: { mood?: Mood; className?: string }) {
  const happy = mood === "thriving";
  const halo = happy ? "#10b981" : "#f59e0b";
  return (
    <svg
      viewBox="0 0 240 240"
      className={className}
      role="img"
      aria-label={happy ? "Meera, a small-business owner, relaxed while her business runs itself" : "Meera, a small-business owner, overwhelmed by messages at night"}
    >
      {/* soft mood halo */}
      <circle cx="120" cy="120" r="92" fill={halo} opacity="0.12" />
      <circle cx="120" cy="120" r="70" fill={halo} opacity="0.10" />

      {/* ── Meera ───────────────────────────────────────────────── */}
      {/* kurta / shoulders (brand violet) */}
      <path d="M70 210c0-30 22-52 50-52s50 22 50 52z" fill="#5448d9" />
      <path d="M70 210c0-30 22-52 50-52s50 22 50 52z" fill="#fff" opacity="0.06" />
      {/* dupatta accent */}
      <path d="M120 158c-18 0-33 9-42 24l12 8c6-10 17-16 30-16z" fill="#7b42e5" />
      {/* neck */}
      <rect x="112" y="138" width="16" height="22" rx="8" fill="#e0a173" />
      {/* head */}
      <circle cx="120" cy="112" r="30" fill="#ecb189" />
      {/* hair: bun + crown */}
      <circle cx="120" cy="80" r="13" fill="#2a2540" />
      <path d="M92 110c0-20 12-34 28-34s28 14 28 34c-6-8-16-12-28-12s-22 4-28 12z" fill="#2a2540" />
      {/* bindi */}
      <circle cx="120" cy="96" r="2.4" fill="#7b42e5" />

      {/* eyes */}
      <circle cx="110" cy="110" r="2.8" fill="#2a2540" />
      <circle cx="130" cy="110" r="2.8" fill="#2a2540" />
      {/* brows + mouth + (stress) sweat — mood-driven */}
      {happy ? (
        <>
          <path d="M104 104q6-4 12 0" stroke="#2a2540" strokeWidth="2" fill="none" strokeLinecap="round" />
          <path d="M124 104q6-4 12 0" stroke="#2a2540" strokeWidth="2" fill="none" strokeLinecap="round" />
          {/* smile */}
          <path d="M112 122q8 8 16 0" stroke="#2a2540" strokeWidth="2.4" fill="none" strokeLinecap="round" />
          {/* cheeks */}
          <circle cx="103" cy="118" r="3.5" fill="#f0a6a6" opacity="0.6" />
          <circle cx="137" cy="118" r="3.5" fill="#f0a6a6" opacity="0.6" />
        </>
      ) : (
        <>
          <path d="M104 102l12 3" stroke="#2a2540" strokeWidth="2" fill="none" strokeLinecap="round" />
          <path d="M136 102l-12 3" stroke="#2a2540" strokeWidth="2" fill="none" strokeLinecap="round" />
          {/* worried mouth */}
          <path d="M113 124q7-5 14 0" stroke="#2a2540" strokeWidth="2.2" fill="none" strokeLinecap="round" />
          {/* sweat drop */}
          <path d="M146 104c3 4 5 7 5 10a5 5 0 11-10 0c0-3 2-6 5-10z" fill="#38bdf8" opacity="0.85" />
        </>
      )}

      {/* phone in hand */}
      <g transform="rotate(-12 150 176)">
        <rect x="138" y="150" width="26" height="44" rx="6" fill="#2a2540" />
        <rect x="141" y="155" width="20" height="34" rx="3" fill={happy ? "#0b3b2e" : "#0B141A"} />
        {happy ? (
          <path d="M146 172l4 4 7-8" stroke="#34d399" strokeWidth="2.4" fill="none" strokeLinecap="round" strokeLinejoin="round" />
        ) : (
          <>
            <rect x="144" y="160" width="14" height="3" rx="1.5" fill="#3b4a54" />
            <rect x="144" y="166" width="14" height="3" rx="1.5" fill="#3b4a54" />
            <rect x="144" y="172" width="9" height="3" rx="1.5" fill="#3b4a54" />
          </>
        )}
      </g>

      {/* ── floating context motifs ─────────────────────────────── */}
      {happy ? (
        <>
          <g className="animate-float" style={{ transformOrigin: "center", animationDelay: "-0.5s" }}>
            <circle cx="56" cy="78" r="16" fill="#10b981" />
            <path d="M49 78l5 5 9-10" stroke="#fff" strokeWidth="2.6" fill="none" strokeLinecap="round" strokeLinejoin="round" />
          </g>
          <g className="animate-float" style={{ animationDelay: "-2s" }}>
            <circle cx="188" cy="70" r="15" fill="#7b42e5" />
            <text x="188" y="76" textAnchor="middle" fontSize="15" fontWeight="700" fill="#fff">₹</text>
          </g>
          <path className="animate-float" style={{ animationDelay: "-1.2s" }} d="M64 150l8-9 6 5 10-13" stroke="#10b981" strokeWidth="3" fill="none" strokeLinecap="round" strokeLinejoin="round" />
          <path d="M196 140l3 6 6 1-4 5 1 6-6-3-6 3 1-6-4-5 6-1z" fill="#fbbf24" className="animate-float" style={{ animationDelay: "-2.6s" }} />
        </>
      ) : (
        <>
          {/* chaotic notification bubbles */}
          <g className="animate-float" style={{ animationDelay: "-0.3s" }}>
            <path d="M40 64h28a8 8 0 018 8v14a8 8 0 01-8 8H56l-8 8v-8h-8a8 8 0 01-8-8V72a8 8 0 018-8z" fill="#ef4444" />
            <text x="54" y="86" textAnchor="middle" fontSize="16" fontWeight="800" fill="#fff">!</text>
          </g>
          <g className="animate-float" style={{ animationDelay: "-1.8s" }}>
            <path d="M176 56h26a8 8 0 018 8v12a8 8 0 01-8 8h-12l-7 7v-7h-7a8 8 0 01-8-8V64a8 8 0 018-8z" fill="#f59e0b" />
            <text x="189" y="76" textAnchor="middle" fontSize="14" fontWeight="800" fill="#fff">?</text>
          </g>
          {/* unread count badge */}
          <g className="animate-float" style={{ animationDelay: "-1s" }}>
            <circle cx="186" cy="120" r="14" fill="#ef4444" />
            <text x="186" y="125" textAnchor="middle" fontSize="13" fontWeight="800" fill="#fff">17</text>
          </g>
          {/* late clock */}
          <g className="animate-float" style={{ animationDelay: "-2.4s" }}>
            <circle cx="52" cy="138" r="15" fill="#fff" stroke="#94a3b8" strokeWidth="2" />
            <path d="M52 138V129M52 138l7 4" stroke="#475569" strokeWidth="2.2" strokeLinecap="round" />
          </g>
        </>
      )}
    </svg>
  );
}
