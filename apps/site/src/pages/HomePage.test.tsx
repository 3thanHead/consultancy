import { render, screen, within } from "@testing-library/react";
import { afterEach, vi } from "vitest";
import { home } from "@/content/home";
import { services } from "@/content/services";
import { CONTACT_EMAIL, consultation } from "@/content/site";
import { HomePage } from "./HomePage";

afterEach(() => {
  vi.restoreAllMocks();
  // jsdom has no scrollIntoView; the scroll tests add a fake one.
  delete (Element.prototype as Partial<Element>).scrollIntoView;
  window.history.replaceState(null, "", "/");
});

const section = (name: string) => screen.getByRole("region", { name });

test("leads with the hero headline and the main action", () => {
  render(<HomePage />);
  expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
    "Put the busywork on autopilot.",
  );
  expect(screen.getByText(home.hero.lead)).toBeInTheDocument();
  const hero = section(home.hero.title);
  expect(within(hero).getByRole("link", { name: consultation.label })).toHaveAttribute(
    "href",
    "/consultation",
  );
});

test("shows the sections in the brief's order, each with its anchor", () => {
  const { container } = render(<HomePage />);
  const ids = [...container.querySelectorAll("section[id]")].map((s) => s.id);
  expect(ids).toEqual(["automate", "example", "how-it-works", "services", "contact"]);
  for (const title of [
    home.automate.title,
    home.example.title,
    home.howItWorks.title,
    home.services.title,
    home.contact.title,
  ]) {
    expect(screen.getByRole("heading", { level: 2, name: title })).toBeInTheDocument();
  }
});

test("the hero mockup is captioned illustrative and shows Needs approval", () => {
  render(<HomePage />);
  const mockup = screen.getByRole("figure", { name: "Illustrative vendor onboarding flow" });
  const steps = within(mockup).getAllByRole("listitem");
  expect(steps).toHaveLength(4);
  expect(within(steps[2]!).getByText("Needs approval")).toBeInTheDocument();
  expect(within(steps[0]!).getByText("Done")).toBeInTheDocument();
  expect(within(steps[3]!).getByText("Waiting")).toBeInTheDocument();
});

test("the example is marked illustrative and says what's agreed in scoping", () => {
  render(<HomePage />);
  const example = section(home.example.title);
  expect(within(example).getByText("Illustrative")).toBeInTheDocument();
  expect(
    within(example)
      .getAllByRole("listitem")
      .map((li) => li.querySelector("h3")?.textContent),
  ).toEqual([
    "Vendor packet received",
    "Fields extracted and checked",
    "Human approval",
    "Record updated and logged",
  ]);
  expect(within(example).getByText(/agreed with you during scoping/)).toBeInTheDocument();
});

test("how it works shows three steps, then the build and maintenance blocks", () => {
  render(<HomePage />);
  const how = section(home.howItWorks.title);
  for (const title of [
    "Scope one workflow",
    "Build and test it",
    "Launch and hand it over",
    "One-time build",
    "Optional monthly maintenance",
  ]) {
    expect(within(how).getByRole("heading", { level: 3, name: title })).toBeInTheDocument();
  }
});

test("the contact button opens the intake form, and the email address stays", () => {
  render(<HomePage />);
  const contact = section(home.contact.title);
  expect(within(contact).getByRole("link", { name: consultation.label })).toHaveAttribute(
    "href",
    "/consultation",
  );
  expect(within(contact).getByRole("link", { name: CONTACT_EMAIL })).toHaveAttribute(
    "href",
    `mailto:${CONTACT_EMAIL}`,
  );
});

test("every page string comes from the content file", () => {
  const { container } = render(<HomePage />);
  const text = container.textContent ?? "";
  const strings: string[] = [];
  const collect = (value: unknown) => {
    if (typeof value === "string") strings.push(value);
    else if (value && typeof value === "object") Object.values(value).forEach(collect);
  };
  collect(home);
  collect(services);
  // Every visible line is one of the content strings, so nothing is hard-coded.
  const rendered = [...container.querySelectorAll("h1, h2, h3, p, span, a, figcaption, li code")]
    .filter((el) => el.children.length === 0)
    .map((el) => el.textContent?.trim() ?? "")
    .filter(Boolean);
  const allowed = new Set([
    ...strings,
    consultation.label,
    CONTACT_EMAIL,
    "Done",
    "Needs approval",
    "Waiting",
  ]);
  expect(rendered.filter((t) => !allowed.has(t))).toEqual([]);
  expect(text).not.toMatch(/consultancy/i);
});

test("arriving with a section's anchor scrolls to that section", () => {
  const scroll = vi.fn();
  Element.prototype.scrollIntoView = scroll;
  window.history.replaceState(null, "", "/#contact");
  render(<HomePage />);
  expect(scroll).toHaveBeenCalledTimes(1);
  expect(scroll.mock.contexts[0]).toHaveProperty("id", "contact");
});

test("arriving without an anchor doesn't scroll", () => {
  const scroll = vi.fn();
  Element.prototype.scrollIntoView = scroll;
  render(<HomePage />);
  expect(scroll).not.toHaveBeenCalled();
});

test("each service links to its part of the services page", () => {
  render(<HomePage />);
  const more = section(home.services.title);
  for (const s of services) {
    expect(within(more).getByRole("link", { name: s.title })).toHaveAttribute(
      "href",
      `/services#${s.id}`,
    );
    expect(within(more).getByText(s.summary)).toBeInTheDocument();
  }
  expect(within(more).getByRole("link", { name: home.services.more })).toHaveAttribute(
    "href",
    "/services",
  );
});
