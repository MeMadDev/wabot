// PhoneFrame — the shared demo-phone shell, framed exactly like the hero mockup
// (same bezel gradient, 3rem radius, notch + home indicator, layered drifting
// glow) so every customer-side demo reads as the same device family. The screen
// color is a prop because chat apps are dark (WhatsApp) while web pages and
// Instagram DMs are light.

export default function PhoneFrame({
  screen = "#ffffff",
  dark = false,
  children,
}: {
  /** Screen background color (fills notch + home-indicator strips too). */
  screen?: string;
  /** Dark screens get subtler notch/home-bar contrast. */
  dark?: boolean;
  children: React.ReactNode;
}) {
  return (
    <div className="relative mx-auto w-full max-w-[300px]">
      <div
        className="pointer-events-none absolute -inset-10 animate-drift rounded-full bg-orange-500/15 blur-3xl"
        aria-hidden
      />
      <div
        className="pointer-events-none absolute -inset-2 animate-drift-slow rounded-full bg-brand-light/10 blur-2xl"
        aria-hidden
      />

      <div className="relative rounded-[3rem] bg-gradient-to-b from-slate-700 to-slate-900 p-[3px] shadow-2xl shadow-slate-900/40">
        <div className="overflow-hidden rounded-[2.9rem]" style={{ backgroundColor: screen }}>
          {/* Notch */}
          <div className="flex h-7 items-center justify-center">
            <div className={`h-4 w-20 rounded-full ${dark ? "bg-black/70" : "bg-slate-900/90"}`} />
          </div>

          {children}

          {/* Home indicator */}
          <div className="flex h-5 items-center justify-center">
            <div className={`h-1 w-24 rounded-full ${dark ? "bg-slate-700" : "bg-slate-300"}`} />
          </div>
        </div>
      </div>
    </div>
  );
}
