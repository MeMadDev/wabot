"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import NoticePage from "@/components/NoticePage";
import { useVertical } from "@/components/VerticalProvider";
import { PET_HOME } from "@/lib/pets";

// The full-page "coming soon" notice for a pillar route that is built but not sold in
// Phase 1 (rendered by that route's layout instead of the page, so a typed URL or an old
// link can't reach a half-launched screen). Used by /connector and /instagram. Pet mode
// has neither in its menu: a typed URL goes to Today instead.
export default function ComingSoonLock({ title, body }: { title: string; body: string }) {
  const { isPet } = useVertical();
  const router = useRouter();
  useEffect(() => {
    if (isPet) router.replace(PET_HOME);
  }, [isPet, router]);
  if (isPet) return null;
  return (
    <NoticePage
      icon="🔒"
      title={title}
      body={body}
      actions={[
        { label: "Go to dashboard", href: "/" },
        { label: "See plans", href: "/billing" },
      ]}
    />
  );
}
