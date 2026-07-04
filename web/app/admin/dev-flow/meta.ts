// Shared display metadata for the Dev Flow admin pages (list + flow view).
// Single source for agent labels, ticket-status colours and stage definitions
// so the list and detail screens never drift (R1/R3).
import type {
  DevAgent,
  DevTicketStatus,
  DevStage,
  DevelopmentStatus,
} from "@/lib/api";

// Short, human labels for the agent hats (the hand-off arrow shows these).
export const AGENT_LABEL: Record<DevAgent, string> = {
  "pm-tech-lead": "PM / Tech Lead",
  "product-designer": "Product Designer",
  "db-architect": "DB Architect",
  "backend-engineer": "Backend",
  "frontend-engineer": "Frontend",
  "security-auditor": "Security",
  "qa-blackbox": "QA (black-box)",
};

export function agentLabel(a: DevAgent): string {
  return AGENT_LABEL[a] ?? a;
}

// Ticket status palette. Distinct, semantic colours — same family the Tasks
// board uses so the admin panel reads consistently.
export const TICKET_STATUS: Record<DevTicketStatus, { label: string; color: string }> = {
  open: { label: "Open", color: "#94a3b8" },
  in_progress: { label: "In progress", color: "#fbbf24" },
  in_review: { label: "In review", color: "#a78bfa" },
  done: { label: "Done", color: "#10b981" },
  blocked: { label: "Blocked", color: "#f87171" },
};

export function ticketStatus(s: DevTicketStatus) {
  return TICKET_STATUS[s] ?? { label: s, color: "#94a3b8" };
}

// Development-level status (list view).
export const DEV_STATUS: Record<DevelopmentStatus, { label: string; color: string }> = {
  active: { label: "Active", color: "#60a5fa" },
  done: { label: "Done", color: "#10b981" },
  paused: { label: "Paused", color: "#94a3b8" },
};

export function devStatus(s: DevelopmentStatus) {
  return DEV_STATUS[s] ?? { label: s, color: "#94a3b8" };
}

// The three lanes, left → right.
export const STAGES: { value: DevStage; label: string; hint: string }[] = [
  { value: "scope", label: "Scope", hint: "Planning & design hand-offs" },
  { value: "build", label: "Build", hint: "Implementation tickets" },
  { value: "review", label: "Review", hint: "QA & security sign-off" },
];
