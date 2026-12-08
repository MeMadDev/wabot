"use client";

import { MotionConfig } from "framer-motion";

/** framer-motion honours the visitor's reduced-motion setting across the page. */
export default function MotionRoot({ children }: { children: React.ReactNode }) {
  return <MotionConfig reducedMotion="user">{children}</MotionConfig>;
}
