import type { Lead } from "@/api/client";

export const SOURCES: Record<string, string> = {
  contact_us: "Contact Us",
  research_agent: "Research agent",
  web_plugin: "Web plugin",
  manual: "Added by staff",
};

export const STAGES: Record<string, string> = {
  new: "New",
  contacted: "Contacted",
  qualified: "Qualified",
  discovery: "Discovery",
  proposal: "Proposal",
  agreement: "Agreement",
  won: "Won",
  declined: "Declined",
  closed: "Closed",
};

// The service refuses these without a reason.
export const needsReason = (stage: string) => stage === "declined" || stage === "closed";

export const label = (labels: Record<string, string>, value: string) => labels[value] ?? value;

export const leadName = (lead: Lead) => lead.contact?.name ?? lead.company?.name ?? "Unnamed lead";

export const formatTime = (time: string) =>
  new Date(time).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
