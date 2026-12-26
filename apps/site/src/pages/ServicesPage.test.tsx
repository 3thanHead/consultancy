import { render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, vi } from "vitest";
import { home } from "@/content/home";
import { services, servicesPage } from "@/content/services";
import { CONTACT_EMAIL, consultation } from "@/content/site";
import { ServicesPage } from "./ServicesPage";

afterEach(() => {
  delete (Element.prototype as Partial<Element>).scrollIntoView;
  window.history.replaceState(null, "", "/");
});

const renderPage = () =>
  render(
    <MemoryRouter>
      <ServicesPage />
    </MemoryRouter>,
  );

const region = (name: string) => screen.getByRole("region", { name });

test("leads with the page title and links to each service on the page", () => {
  renderPage();
  expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(servicesPage.title);
  const index = screen.getByRole("list", { name: "Services on this page" });
  const links = within(index).getAllByRole("link");
  expect(links.map((l) => l.textContent)).toEqual(services.map((s) => s.title));
  expect(links.map((l) => l.getAttribute("href"))).toEqual(services.map((s) => `#${s.id}`));
});

test("says who we work with, and when we'd recommend something else", () => {
  renderPage();
  const fit = region(servicesPage.fit.title);
  expect(within(fit).getByText(servicesPage.fit.body)).toBeInTheDocument();
  expect(within(fit).getByText(servicesPage.fit.notFit)).toBeInTheDocument();
});

test.each(services)("$title: summary, signs, typical engagement and a consultation link", (s) => {
  const { container } = renderPage();
  const section = region(s.title);
  expect(container.querySelector(`section#${s.id}`)).toBe(section);
  expect(within(section).getByText(s.description)).toBeInTheDocument();

  const signs = within(section).getByRole("heading", { level: 3, name: servicesPage.signsTitle });
  expect(signs).toBeInTheDocument();
  expect(
    within(section)
      .getAllByRole("listitem")
      .map((li) => li.textContent),
  ).toEqual(s.signs);

  const engagement = within(section).getByRole("heading", {
    level: 3,
    name: servicesPage.engagementTitle,
  });
  expect(engagement.parentElement).toHaveTextContent(s.engagement);

  const link = within(section).getByRole("link", { name: consultation.label });
  expect(link).toHaveAttribute("href", "/consultation");
});

test("ends with the consultation and the email address", () => {
  renderPage();
  const closing = region(servicesPage.closing.title);
  expect(within(closing).getByRole("link", { name: consultation.label })).toHaveAttribute(
    "href",
    "/consultation",
  );
  expect(within(closing).getByRole("link", { name: CONTACT_EMAIL })).toHaveAttribute(
    "href",
    `mailto:${CONTACT_EMAIL}`,
  );
  expect(within(closing).getByText(home.contact.emailNote, { exact: false })).toBeInTheDocument();
});

test("arriving with a service's anchor scrolls to it", () => {
  const scroll = vi.fn();
  Element.prototype.scrollIntoView = scroll;
  window.history.replaceState(null, "", "/services#ai-assistants");
  renderPage();
  expect(scroll).toHaveBeenCalledTimes(1);
  expect(scroll.mock.contexts[0]).toHaveProperty("id", "ai-assistants");
});

test("every page string comes from the content files", () => {
  const { container } = renderPage();
  const strings: string[] = [];
  const collect = (value: unknown) => {
    if (typeof value === "string") strings.push(value);
    else if (value && typeof value === "object") Object.values(value).forEach(collect);
  };
  collect(servicesPage);
  collect(services);
  const rendered = [...container.querySelectorAll("h1, h2, h3, p, li, a")]
    .filter((el) => el.children.length === 0)
    .map((el) => el.textContent?.trim() ?? "")
    .filter(Boolean);
  const allowed = new Set([...strings, consultation.label, CONTACT_EMAIL]);
  expect(rendered.filter((t) => !allowed.has(t))).toEqual([]);
  expect(container.textContent).not.toMatch(/consultancy/i);
});
