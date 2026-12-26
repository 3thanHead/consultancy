// Copy every page shares: the header's links, the main action and the
// contact address. Page copy lives in its own file (home.ts, consultation.ts).

export const CONTACT_EMAIL = "hello@linkandsignal.com";

// Every "Book a free consultation" button opens the intake form.
export const consultation = {
  label: "Book a free consultation",
  href: "/consultation",
};

export type Status = "done" | "needs-approval" | "waiting";

export const statusLabel: Record<Status, string> = {
  done: "Done",
  "needs-approval": "Needs approval",
  waiting: "Waiting",
};

export const nav = [
  { label: "What we automate", href: "/#automate" },
  { label: "Example", href: "/#example" },
  { label: "How it works", href: "/#how-it-works" },
  { label: "Services", href: "/services" },
];

// The footer's check that the site reaches the gateway (#51's smoke test).
export const apiStatusLabel = "API status";
