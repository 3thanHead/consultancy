// Copy for the intake form page (/consultation), and the form's rules. The
// lead service checks the same rules (apps/lead/internal/lead/intake.go), so
// change both together.

export type IntakeField = "name" | "email" | "company" | "website" | "phone" | "workflow";

export type IntakeValues = Record<IntakeField, string>;

export type FieldCopy = {
  label: string;
  hint?: string;
  // What to say when it's left empty; a field without one is optional.
  required?: string;
  autoComplete: string;
  max: number;
};

export const consultationPage = {
  title: "Book a free consultation",
  lead: "Tell us about one workflow you'd like off your team's plate. We'll read it and reply by email to set up a call.",
  optional: "(optional)",
  required: "Fields without (optional) are required.",
  submit: "Send request",
  sending: "Sending…",
  errorSummary: "Please fix the fields marked below.",
  failed: "Your request couldn't be sent. Please try again, or email us at",
  tooMany:
    "Too many requests from your network. Please wait a few minutes and try again, or email us at",
  noScript: "This form needs JavaScript. Without it, email us at",
  // The honeypot: hidden from people, so only bots fill it in.
  trapLabel: "Leave this field empty",
  done: {
    title: "Thanks, we've got it",
    body: "We'll read your request and reply by email to set up your free consultation.",
    home: "Back to the home page",
  },
  emailNote: "Prefer email? Write to us at",

  fields: {
    name: { label: "Your name", required: "Enter your name.", autoComplete: "name", max: 200 },
    email: {
      label: "Work email",
      required: "Enter your email address.",
      autoComplete: "email",
      max: 200,
    },
    company: {
      label: "Company",
      required: "Enter your company's name.",
      autoComplete: "organization",
      max: 200,
    },
    website: { label: "Company website", autoComplete: "url", max: 200 },
    phone: { label: "Phone", autoComplete: "tel", max: 40 },
    workflow: {
      label: "Which workflow would you like to automate?",
      hint: "What your team does by hand today, the tools involved, how often it happens and who approves it.",
      required: "Tell us about the workflow.",
      autoComplete: "off",
      max: 5000,
    },
  } satisfies Record<IntakeField, FieldCopy>,

  errors: {
    emailFormat: "Enter an email address such as name@company.com.",
    website: "Enter a website such as company.com.",
    tooLong: (max: number) => `Keep this under ${max.toLocaleString("en-US")} characters.`,
  },
};

export const intakeFields: IntakeField[] = [
  "name",
  "email",
  "company",
  "website",
  "phone",
  "workflow",
];

const emailPattern = /^[^\s@<>()",;:]+@[^\s@<>()",;:]+\.[^\s@<>()",;:]+$/;
const domainPattern = /^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$/;

// The domain a website is known by ("https://www.acme.com/about" → "acme.com"),
// or null if it isn't one.
export function websiteDomain(value: string): string | null {
  let text = value.trim().toLowerCase();
  if (!text.includes("://")) text = `https://${text}`;
  try {
    const url = new URL(text);
    if ((url.protocol !== "http:" && url.protocol !== "https:") || url.username) return null;
    const host = url.hostname.replace(/^www\./, "");
    return domainPattern.test(host) ? host : null;
  } catch {
    return null;
  }
}

// What's wrong with each field, in the words shown next to it. Empty when the
// form can be sent.
export function validateIntake(values: IntakeValues): Partial<Record<IntakeField, string>> {
  const { fields, errors } = consultationPage;
  const out: Partial<Record<IntakeField, string>> = {};
  for (const field of intakeFields) {
    const value = values[field].trim();
    const copy: FieldCopy = fields[field];
    if (!value) {
      if (copy.required) out[field] = copy.required;
    } else if ([...value].length > copy.max) {
      out[field] = errors.tooLong(copy.max);
    }
  }
  if (!out.email && values.email.trim() && !emailPattern.test(values.email.trim())) {
    out.email = errors.emailFormat;
  }
  if (!out.website && values.website.trim() && websiteDomain(values.website) === null) {
    out.website = errors.website;
  }
  return out;
}
