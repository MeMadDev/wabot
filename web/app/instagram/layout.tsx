import ComingSoonLock from "@/components/ComingSoonLock";

// Instagram is LOCKED for Phase 1: Instagram App Review isn't submitted, so connecting
// can't work for customers yet. The page code stays in place; a typed URL or an old link
// lands on this notice instead. To unlock: delete this file.
export default function InstagramLayout({ children: _children }: { children: React.ReactNode }) {
  void _children;
  return (
    <ComingSoonLock
      title="Instagram — coming soon"
      body="Auto-replies to Instagram DMs and comments will be available soon. Right now SmartSeller runs your WhatsApp AI — set it up and start answering customers."
    />
  );
}
