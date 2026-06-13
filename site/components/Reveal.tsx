"use client";

import { motion } from "framer-motion";
import type { ReactNode } from "react";

// Reveal — a tiny framer-motion wrapper that fades + lifts its children into view on
// scroll (once). Used across the marketing sections to give the page life. It's a
// client component, safe to use inside the (server) section components.
export default function Reveal({
  children,
  delay = 0,
  y = 24,
  className,
}: {
  children: ReactNode;
  delay?: number;
  y?: number;
  className?: string;
}) {
  return (
    <motion.div
      className={className}
      initial={{ opacity: 0, y }}
      whileInView={{ opacity: 1, y: 0 }}
      viewport={{ once: true, margin: "-80px" }}
      transition={{ duration: 0.55, delay, ease: [0.22, 1, 0.36, 1] }}
    >
      {children}
    </motion.div>
  );
}
