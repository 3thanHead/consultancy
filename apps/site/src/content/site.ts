// Copy every page shares: the header's links, the main action and the
// contact address. Page copy lives in its own file (home.ts).

export const CONTACT_EMAIL = "hello@linkandsignal.com";

// Every "Book a free consultation" button goes here. Until the intake form
// (#93) exists, that's the Contact section, which opens an email.
export const consultation = {
  label: "Book a free consultation",
  href: "/#contact",
};

const brief = [
  "Hi Link & Signal,",
  "",
  "I'd like a free consultation about one workflow.",
  "",
  "What we do by hand today:",
  "Tools involved (email, spreadsheets, apps):",
  "Roughly how often it happens:",
  "Who reviews or approves it:",
  "",
  "Name, company and phone (optional):",
].join("\n");

export const contactMailto = `mailto:${CONTACT_EMAIL}?subject=${encodeURIComponent(
  "Free consultation",
)}&body=${encodeURIComponent(brief)}`;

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
];

// The footer's check that the site reaches the gateway (#51's smoke test).
export const apiStatusLabel = "API status";
