// Meera — our recurring small-business-owner persona, drawn as a detailed flat
// on-brand SVG (no external assets, scales crisply, perfectly purple). She threads a
// struggle → growth story across the page: "overwhelmed" in the Problem section &
// per-pillar Features, "thriving" in the Hero chip and closing CTA.
//
// variant="full"  → head-to-shoulders scene with phone + floating context motifs.
// variant="face"  → head-only crop for tiny inline use (the per-pillar before→after).

type Mood = "overwhelmed" | "thriving";
type Variant = "full" | "face";

/* Shared face — eyes, brows, nose, lips, bindi, earrings — drawn around (cx,cy). */
function Face({ happy, cx, cy, r }: { happy: boolean; cx: number; cy: number; r: number }) {
  const s = r / 30; // scale relative to the 30-radius reference head
  const P = (x: number, y: number) => `${cx + x * s},${cy + y * s}`;
  return (
    <g>
      {/* ears + jhumka earrings */}
      <circle cx={cx - 29 * s} cy={cy + 4 * s} r={5 * s} fill="#e0a173" />
      <circle cx={cx + 29 * s} cy={cy + 4 * s} r={5 * s} fill="#e0a173" />
      <circle cx={cx - 29 * s} cy={cy + 12 * s} r={3 * s} fill="#f5b53d" />
      <circle cx={cx + 29 * s} cy={cy + 12 * s} r={3 * s} fill="#f5b53d" />
      {/* brows */}
      {happy ? (
        <>
          <path d={`M ${P(-16, -8)} q ${6 * s} ${-4 * s} ${12 * s} 0`} stroke="#2a2540" strokeWidth={2 * s} fill="none" strokeLinecap="round" />
          <path d={`M ${P(4, -8)} q ${6 * s} ${-4 * s} ${12 * s} 0`} stroke="#2a2540" strokeWidth={2 * s} fill="none" strokeLinecap="round" />
        </>
      ) : (
        <>
          <path d={`M ${P(-16, -10)} l ${12 * s} ${3 * s}`} stroke="#2a2540" strokeWidth={2 * s} fill="none" strokeLinecap="round" />
          <path d={`M ${P(16, -10)} l ${-12 * s} ${3 * s}`} stroke="#2a2540" strokeWidth={2 * s} fill="none" strokeLinecap="round" />
        </>
      )}
      {/* eyes (+ lashes when happy) */}
      <circle cx={cx - 10 * s} cy={cy - 1 * s} r={2.8 * s} fill="#2a2540" />
      <circle cx={cx + 10 * s} cy={cy - 1 * s} r={2.8 * s} fill="#2a2540" />
      {happy && (
        <>
          <path d={`M ${P(-14, -3)} l ${-3 * s} ${-2 * s}`} stroke="#2a2540" strokeWidth={1.4 * s} strokeLinecap="round" />
          <path d={`M ${P(14, -3)} l ${3 * s} ${-2 * s}`} stroke="#2a2540" strokeWidth={1.4 * s} strokeLinecap="round" />
        </>
      )}
      {/* nose */}
      <path d={`M ${P(0, 0)} q ${-2 * s} ${5 * s} ${1 * s} ${6 * s}`} stroke="#d99d76" strokeWidth={1.6 * s} fill="none" strokeLinecap="round" />
      {/* lips */}
      {happy ? (
        <path d={`M ${P(-8, 11)} q ${8 * s} ${8 * s} ${16 * s} 0 q ${-8 * s} ${3 * s} ${-16 * s} 0`} fill="#c2607a" />
      ) : (
        <path d={`M ${P(-7, 13)} q ${7 * s} ${-4 * s} ${14 * s} 0`} stroke="#b3566e" strokeWidth={2.2 * s} fill="none" strokeLinecap="round" />
      )}
      {/* cheeks */}
      <circle cx={cx - 19 * s} cy={cy + 7 * s} r={3.4 * s} fill="#f0a6a6" opacity="0.55" />
      <circle cx={cx + 19 * s} cy={cy + 7 * s} r={3.4 * s} fill="#f0a6a6" opacity="0.55" />
      {/* bindi */}
      <circle cx={cx} cy={cy - 15 * s} r={2.4 * s} fill="#7b42e5" />
    </g>
  );
}

function Head({ happy, cx, cy, r }: { happy: boolean; cx: number; cy: number; r: number }) {
  const s = r / 30;
  return (
    <g>
      {/* hair bun behind */}
      <circle cx={cx} cy={cy - 30 * s} r={13 * s} fill="#241f38" />
      {/* gajra (flower garland) on the bun */}
      <circle cx={cx - 8 * s} cy={cy - 34 * s} r={3 * s} fill="#fff" opacity="0.9" />
      <circle cx={cx} cy={cy - 37 * s} r={3 * s} fill="#fde68a" />
      <circle cx={cx + 8 * s} cy={cy - 34 * s} r={3 * s} fill="#fff" opacity="0.9" />
      {/* face skin */}
      <ellipse cx={cx} cy={cy} rx={r} ry={r * 1.06} fill="#ecb189" />
      {/* hair: centre-parted crown + side strands */}
      <path d={`M ${cx - r} ${cy - 2 * s} q ${-2 * s} ${-30 * s} ${r} ${-32 * s} q ${r + 2 * s} ${2 * s} ${r} ${32 * s} q ${-8 * s} ${-14 * s} ${-(r - 6 * s)} ${-14 * s} q ${-(r - 6 * s)} 0 ${-(r - 6 * s)} ${14 * s} z`} fill="#2a2540" />
      <path d={`M ${cx - r + 2 * s} ${cy - 6 * s} q ${-4 * s} ${16 * s} ${2 * s} ${26 * s}`} stroke="#2a2540" strokeWidth={6 * s} fill="none" strokeLinecap="round" />
      <path d={`M ${cx + r - 2 * s} ${cy - 6 * s} q ${4 * s} ${16 * s} ${-2 * s} ${26 * s}`} stroke="#2a2540" strokeWidth={6 * s} fill="none" strokeLinecap="round" />
      <Face happy={happy} cx={cx} cy={cy} r={r} />
    </g>
  );
}

export default function Meera({
  mood = "overwhelmed",
  variant = "full",
  className = "",
}: {
  mood?: Mood;
  variant?: Variant;
  className?: string;
}) {
  const happy = mood === "thriving";

  if (variant === "face") {
    return (
      <svg viewBox="0 0 80 80" className={className} role="img" aria-label={happy ? "Meera, happy" : "Meera, stressed"}>
        <circle cx="40" cy="40" r="38" fill={happy ? "#10b981" : "#f59e0b"} opacity="0.12" />
        <Head happy={happy} cx={40} cy={42} r={22} />
        {happy ? (
          <path d="M14 22l4 4 7-8" stroke="#10b981" strokeWidth="3" fill="none" strokeLinecap="round" strokeLinejoin="round" />
        ) : (
          <text x="64" y="24" textAnchor="middle" fontSize="18" fontWeight="800" fill="#ef4444">!</text>
        )}
      </svg>
    );
  }

  const halo = happy ? "#10b981" : "#f59e0b";
  return (
    <svg viewBox="0 0 260 260" className={className} role="img"
      aria-label={happy ? "Meera, a small-business owner, relaxed while her business runs itself" : "Meera, a small-business owner, overwhelmed by messages at night"}>
      {/* soft mood halo */}
      <circle cx="130" cy="128" r="100" fill={halo} opacity="0.12" />
      <circle cx="130" cy="128" r="74" fill={halo} opacity="0.10" />

      {/* ── body ─────────────────────────────────────────── */}
      {/* kurta torso */}
      <path d="M74 232c0-34 25-58 56-58s56 24 56 58z" fill="#5448d9" />
      <path d="M74 232c0-34 25-58 56-58s56 24 56 58z" fill="#fff" opacity="0.06" />
      {/* gold neckline trim */}
      <path d="M114 176q16 18 32 0l-4 14q-12 9-24 0z" fill="#f5b53d" opacity="0.9" />
      <path d="M118 178q12 12 24 0l-2 8q-10 7-20 0z" fill="#3a2f86" />
      {/* dupatta over the shoulder */}
      <path d="M130 174c-22 0-40 12-50 30l13 9c7-12 21-21 37-21z" fill="#7b42e5" />
      <path d="M93 213l13 9 3-5-13-9z" fill="#5e34c0" />
      {/* sleeve seam */}
      <path d="M84 220q8-22 24-30" stroke="#3a2f86" strokeWidth="2.5" fill="none" opacity="0.5" strokeLinecap="round" />
      {/* arm holding the phone up (right side) */}
      <path d="M176 220c6-16 4-34-10-44l-12 10c8 7 9 18 5 30z" fill="#ecb189" />
      {/* neck */}
      <rect x="121" y="150" width="18" height="24" rx="9" fill="#e0a173" />

      <Head happy={happy} cx={130} cy={120} r={30} />

      {/* phone in the raised hand */}
      <g transform="rotate(-14 160 184)">
        <rect x="146" y="156" width="30" height="50" rx="7" fill="#2a2540" />
        <rect x="149.5" y="161" width="23" height="40" rx="3.5" fill={happy ? "#0b3b2e" : "#0B141A"} />
        {happy ? (
          <path d="M155 181l4 4 8-9" stroke="#34d399" strokeWidth="2.6" fill="none" strokeLinecap="round" strokeLinejoin="round" />
        ) : (
          <>
            <rect x="153" y="167" width="16" height="3" rx="1.5" fill="#3b4a54" />
            <rect x="153" y="174" width="16" height="3" rx="1.5" fill="#3b4a54" />
            <rect x="153" y="181" width="10" height="3" rx="1.5" fill="#3b4a54" />
          </>
        )}
        {/* fingers */}
        <path d="M146 198c-4 1-7 0-9-3" stroke="#e0a173" strokeWidth="4" fill="none" strokeLinecap="round" />
      </g>
      {/* stress sweat drop near the temple */}
      {!happy && <path d="M162 104c3 4 5 7 5 10a5 5 0 11-10 0c0-3 2-6 5-10z" fill="#38bdf8" opacity="0.85" />}

      {/* ── floating context motifs ──────────────────────── */}
      {happy ? (
        <>
          <g className="animate-float" style={{ animationDelay: "-0.5s" }}>
            <circle cx="58" cy="84" r="17" fill="#10b981" />
            <path d="M50 84l5 5 10-11" stroke="#fff" strokeWidth="2.8" fill="none" strokeLinecap="round" strokeLinejoin="round" />
          </g>
          <g className="animate-float" style={{ animationDelay: "-2s" }}>
            <circle cx="206" cy="76" r="16" fill="#7b42e5" />
            <text x="206" y="82" textAnchor="middle" fontSize="16" fontWeight="700" fill="#fff">₹</text>
          </g>
          {/* rising chart */}
          <g className="animate-float" style={{ animationDelay: "-1.2s" }}>
            <path d="M58 168l10-11 7 6 12-15" stroke="#10b981" strokeWidth="3.2" fill="none" strokeLinecap="round" strokeLinejoin="round" />
            <path d="M87 148l1 9-9-1z" fill="#10b981" />
          </g>
          {/* star + heart */}
          <path d="M212 150l3 6 7 1-5 5 1 7-6-3-6 3 1-7-5-5 7-1z" fill="#fbbf24" className="animate-float" style={{ animationDelay: "-2.6s" }} />
          <path d="M40 150c-4-4-10 0-7 5l7 7 7-7c3-5-3-9-7-5z" fill="#f472b6" className="animate-float" style={{ animationDelay: "-1.7s" }} />
        </>
      ) : (
        <>
          <g className="animate-float" style={{ animationDelay: "-0.3s" }}>
            <path d="M40 64h30a9 9 0 019 9v15a9 9 0 01-9 9H58l-9 9v-9h-9a9 9 0 01-9-9V73a9 9 0 019-9z" fill="#ef4444" />
            <text x="55" y="90" textAnchor="middle" fontSize="18" fontWeight="800" fill="#fff">!</text>
          </g>
          <g className="animate-float" style={{ animationDelay: "-1.8s" }}>
            <path d="M192 56h28a9 9 0 019 9v13a9 9 0 01-9 9h-13l-8 8v-8h-7a9 9 0 01-9-9V65a9 9 0 019-9z" fill="#f59e0b" />
            <text x="206" y="78" textAnchor="middle" fontSize="15" fontWeight="800" fill="#fff">?</text>
          </g>
          <g className="animate-float" style={{ animationDelay: "-1s" }}>
            <circle cx="204" cy="128" r="15" fill="#ef4444" />
            <text x="204" y="133" textAnchor="middle" fontSize="14" fontWeight="800" fill="#fff">17</text>
          </g>
          {/* late clock */}
          <g className="animate-float" style={{ animationDelay: "-2.4s" }}>
            <circle cx="50" cy="150" r="16" fill="#fff" stroke="#94a3b8" strokeWidth="2" />
            <path d="M50 150v-10M50 150l8 4" stroke="#475569" strokeWidth="2.4" strokeLinecap="round" />
          </g>
          {/* zzz of exhaustion */}
          <text x="206" y="172" fontSize="14" fontWeight="800" fill="#94a3b8" className="animate-float" style={{ animationDelay: "-2s" }}>z</text>
          <text x="216" y="162" fontSize="10" fontWeight="800" fill="#cbd5e1" className="animate-float" style={{ animationDelay: "-1.4s" }}>z</text>
        </>
      )}
    </svg>
  );
}
