"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { useVertical } from "@/components/VerticalProvider";

// /pet/* is pet mode only. A standard workspace (or one whose pet mode was switched off)
// is sent to the dashboard once the vertical is known; nothing renders meanwhile.
export default function PetLayout({ children }: { children: React.ReactNode }) {
  const { isPet, loading } = useVertical();
  const router = useRouter();
  const away = !loading && !isPet;

  useEffect(() => {
    if (away) router.replace("/");
  }, [away, router]);

  return isPet ? <>{children}</> : null;
}
