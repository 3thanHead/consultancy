// The public site's copy. Components render what's here and hold no copy of
// their own, so wording changes happen in src/content only. The order and the
// hero follow the Link & Signal brief (docs/brand/Link-and-Signal-Claude-Code-Brief.md);
// the services are in services.ts, shared with the services page.

import type { Status } from "./site";

export const home = {
  hero: {
    title: "Put the busywork on autopilot.",
    lead: "Automate document intake, approvals, and system updates without building a team.",
    note: "AI agents handle the routine steps. Your people review the exceptions.",
  },

  // The hero's interface mockup. Illustrative only: no real client data.
  mockup: {
    caption: "Illustrative vendor onboarding flow",
    title: "Vendor onboarding",
    record: "VND-0000",
    steps: [
      { label: "Vendor packet received", time: "09:02", status: "done" },
      { label: "Fields extracted and checked", time: "09:03", status: "done" },
      { label: "Manager approval", time: "09:03", status: "needs-approval" },
      { label: "Vendor record updated", time: "", status: "waiting" },
    ] satisfies { label: string; time: string; status: Status }[],
  },

  automate: {
    id: "automate",
    title: "What we automate",
    lead: "The repeated work that lives in inboxes, documents and spreadsheets.",
    items: [
      {
        title: "Read incoming documents",
        body: "Pull the details out of emails, forms and PDFs, and flag what's missing before anyone has to chase it.",
      },
      {
        title: "Route approvals",
        body: "Send each decision to the right person, and follow up when it's due, so nothing waits in an inbox.",
      },
      {
        title: "Update your records",
        body: "Keep the tools you already use in step, without re-typing the same data into each one.",
      },
    ],
  },

  example: {
    id: "example",
    title: "Example: onboarding a new vendor",
    tag: "Illustrative",
    steps: [
      {
        title: "Vendor packet received",
        body: "A new vendor emails their forms, tax details and banking information.",
      },
      {
        title: "Fields extracted and checked",
        body: "An agent reads the documents, fills in the fields and flags anything missing or inconsistent.",
      },
      {
        title: "Human approval",
        body: "Your reviewer sees the summary and the flags, and approves or sends it back.",
      },
      {
        title: "Record updated and logged",
        body: "The vendor record is created in your system, and every action is logged.",
      },
    ],
    note: "This example is illustrative and uses no client data. File access, retention, review rules and exception handling are agreed with you during scoping.",
  },

  howItWorks: {
    id: "how-it-works",
    title: "How it works",
    steps: [
      {
        title: "Scope one workflow",
        body: "We map one process with you: what comes in, who decides, and where the results go.",
      },
      {
        title: "Build and test it",
        body: "We build it with AI agents under engineer review, and test it on real cases before it goes live.",
      },
      {
        title: "Launch and hand it over",
        body: "It goes live with documentation, and your team knows how to review and run it.",
      },
    ],
    plans: [
      {
        title: "One-time build",
        body: "A fixed scope for one workflow, agreed in writing before work starts. You own what we build.",
      },
      {
        title: "Optional monthly maintenance",
        body: "Monitoring, failed runs, connector upkeep and small adjustments for the workflows in your agreement. Larger changes are quoted separately.",
      },
    ],
  },

  services: {
    id: "services",
    title: "More we build",
    lead: "Automation is where most clients start. When a workflow needs more, we build that too.",
    // The services themselves are in services.ts, shared with /services.
    more: "See what each service includes",
  },

  contact: {
    id: "contact",
    title: "Tell us about one workflow",
    lead: "A free call to look at one process you'd like off your team's plate. You'll leave with an honest view of whether it's worth automating.",
    action: "Book a free consultation",
    emailNote: "Or write to us at",
  },
};
