import ComingSoonLock from "@/components/ComingSoonLock";

// Connections is LOCKED for Phase 1 (WhatsApp-only launch, founder 2026-12-06).
// The page code stays in place; this layout shows a coming-soon notice instead of
// rendering it, so a typed URL or an old link can't reach the half-launched hub.
// To unlock: delete this file (and the `locked` prop on the Sidebar item).
export default function ConnectorLayout({ children: _children }: { children: React.ReactNode }) {
  void _children;
  return (
    <ComingSoonLock
      title="Connections — coming soon"
      body="Linking an external store or a courier will be available soon. Right now SmartSeller runs your WhatsApp AI — set it up and start answering customers."
    />
  );
}
