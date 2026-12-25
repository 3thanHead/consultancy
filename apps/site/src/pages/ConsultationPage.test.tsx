import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, vi } from "vitest";
import { consultationPage as copy } from "@/content/consultation";
import { CONTACT_EMAIL } from "@/content/site";
import { ConsultationPage } from "./ConsultationPage";

afterEach(() => vi.restoreAllMocks());

const renderPage = () =>
  render(
    <MemoryRouter>
      <ConsultationPage />
    </MemoryRouter>,
  );

const reply = (status: number, body?: unknown) =>
  vi
    .spyOn(globalThis, "fetch")
    .mockResolvedValue(new Response(body === undefined ? null : JSON.stringify(body), { status }));

const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

function fillIn() {
  type(copy.fields.name.label, "Ana Silva");
  type(copy.fields.email.label, "ana@acme.example");
  type(copy.fields.company.label, "Acme");
  type(copy.fields.workflow.label, "Vendor forms by hand");
}

const submit = () => fireEvent.click(screen.getByRole("button", { name: copy.submit }));

test("asks for each field, marking the optional ones", () => {
  renderPage();
  expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(copy.title);
  for (const field of ["name", "email", "company", "workflow"] as const) {
    expect(screen.getByLabelText(copy.fields[field].label)).toBeRequired();
  }
  expect(screen.getByLabelText(`${copy.fields.website.label} ${copy.optional}`)).not.toBeRequired();
  expect(screen.getByLabelText(`${copy.fields.phone.label} ${copy.optional}`)).not.toBeRequired();
  expect(screen.getByLabelText(copy.fields.workflow.label)).toHaveAccessibleDescription(
    copy.fields.workflow.hint,
  );
  expect(screen.getByRole("link", { name: CONTACT_EMAIL })).toHaveAttribute(
    "href",
    `mailto:${CONTACT_EMAIL}`,
  );
});

test("the honeypot is hidden from people", () => {
  renderPage();
  expect(screen.queryByRole("textbox", { name: copy.trapLabel })).toBeNull(); // not in the accessibility tree
  const trap = document.getElementById("intake-nickname")!;
  expect(trap).toHaveAttribute("tabindex", "-1");
  expect(trap.closest("[aria-hidden='true']")).not.toBeNull();
});

test("an empty form shows what's missing and sends nothing", async () => {
  const fetch = reply(202, { status: "received" });
  renderPage();
  submit();

  expect(fetch).not.toHaveBeenCalled();
  const name = screen.getByLabelText(copy.fields.name.label);
  expect(name).toHaveAttribute("aria-invalid", "true");
  expect(name).toHaveAccessibleDescription(copy.fields.name.required);
  const summary = screen.getByText(copy.errorSummary).parentElement!;
  await waitFor(() => expect(summary).toHaveFocus());
  expect(within(summary).getAllByRole("link")).toHaveLength(4);

  fireEvent.click(within(summary).getByRole("link", { name: copy.fields.email.required }));
  expect(screen.getByLabelText(copy.fields.email.label)).toHaveFocus();
});

test("a filled-in form is sent and thanks the visitor", async () => {
  const fetch = reply(202, { status: "received" });
  renderPage();
  fillIn();
  type(`${copy.fields.website.label} ${copy.optional}`, "acme.example");
  submit();

  const done = await screen.findByRole("heading", { level: 1, name: copy.done.title });
  // Focus moves in an effect after the heading appears.
  await waitFor(() => expect(done).toHaveFocus());
  expect(screen.getByRole("link", { name: copy.done.home })).toHaveAttribute("href", "/");
  expect(fetch).toHaveBeenCalledTimes(1);
  const [url, init] = fetch.mock.calls[0]!;
  expect(url).toBe("/api/v1/intake");
  expect(JSON.parse(init!.body as string)).toEqual({
    name: "Ana Silva",
    email: "ana@acme.example",
    company: "Acme",
    website: "acme.example",
    phone: "",
    workflow: "Vendor forms by hand",
    nickname: "",
  });
});

test("shows the field errors the server returns", async () => {
  reply(400, { error: "some fields need fixing", fields: { email: "Use your work email." } });
  renderPage();
  fillIn();
  submit();

  const email = screen.getByLabelText(copy.fields.email.label);
  await waitFor(() => expect(email).toHaveAccessibleDescription("Use your work email."));
  expect(screen.getByRole("button", { name: copy.submit })).toBeEnabled();
});

test.each([
  [429, copy.tooMany],
  [500, copy.failed],
  [502, copy.failed],
])("a %i says what to do, and offers the email address", async (status, message) => {
  reply(status, status === 429 ? { error: "too many requests" } : undefined);
  renderPage();
  fillIn();
  submit();

  const text = await screen.findByText(
    (_, el) => el?.tagName === "P" && el.textContent === `${message} ${CONTACT_EMAIL}.`,
  );
  expect(within(text).getByRole("link", { name: CONTACT_EMAIL })).toBeInTheDocument();
  // What the visitor typed is still there to send again.
  expect(screen.getByLabelText(copy.fields.name.label)).toHaveValue("Ana Silva");
});

test("a network failure keeps the form", async () => {
  vi.spyOn(globalThis, "fetch").mockRejectedValue(new TypeError("offline"));
  renderPage();
  fillIn();
  submit();
  expect(await screen.findByText(copy.failed, { exact: false })).toBeInTheDocument();
});
