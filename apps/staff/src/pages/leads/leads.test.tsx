import { fireEvent, render, screen, within } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { afterEach, vi } from "vitest";
import type { Lead, LeadChange } from "@/api/client";
import { routes } from "@/router";

afterEach(() => vi.restoreAllMocks());

const lead: Lead = {
  id: "l1",
  source: "contact_us",
  stage: "new",
  owner: "",
  company: { name: "Acme", domain: "acme.example" },
  contact: { name: "Ana", email: "ana@acme.example" },
  notes: "Wants a dashboard",
  created_at: "2026-12-12T10:00:00Z",
  next_stages: ["contacted", "declined"],
};

type Reply = [status: number, body: unknown];

// serve answers requests by "METHOD path" (without the query) and returns
// the requests made.
function serve(replies: Record<string, Reply | (() => Reply)>) {
  const all: typeof replies = {
    "GET /me": [200, { email: "me@example.com" }],
    "GET /leads/owners": [200, { owners: ["kim@example.com"] }],
    ...replies,
  };
  const calls: string[] = [];
  vi.spyOn(globalThis, "fetch").mockImplementation((input, init) => {
    const url = String(input).replace("/api/v1", "");
    const method = init?.method ?? "GET";
    calls.push(`${method} ${url}${init?.body ? ` ${String(init.body)}` : ""}`);
    const reply = all[`${method} ${url.split("?")[0]}`] ?? [500, {}];
    const [status, body] = typeof reply === "function" ? reply() : reply;
    return Promise.resolve(new Response(JSON.stringify(body), { status }));
  });
  return calls;
}

const open = (path: string) =>
  render(<RouterProvider router={createMemoryRouter(routes, { initialEntries: [path] })} />);

const choose = (name: string, value: string) =>
  fireEvent.change(screen.getByRole("combobox", { name }), { target: { value } });

test("lists leads and filters them", async () => {
  const calls = serve({ "GET /leads": [200, { leads: [lead] }] });
  open("/");
  const row = (await screen.findByRole("link", { name: "Ana" })).closest("tr")!;
  for (const text of ["Acme", "Contact Us", "New", "Nobody"])
    expect(within(row).getByText(text)).toBeInTheDocument();
  expect(screen.getByText("me@example.com")).toBeInTheDocument();

  choose("Stage", "new");
  choose("Owner", "none");
  fireEvent.change(screen.getByRole("searchbox"), { target: { value: " acme " } });
  fireEvent.submit(screen.getByRole("search"));
  await screen.findByRole("link", { name: "Ana" });
  expect(calls.at(-1)).toBe("GET /leads?q=acme&stage=new&owner=none&limit=200");
});

test("says when there are no leads, or none that match", async () => {
  serve({ "GET /leads": [200, { leads: [] }] });
  const { unmount } = open("/leads");
  expect(await screen.findByText("No leads yet.")).toBeInTheDocument();
  unmount();
  open("/leads?stage=won");
  expect(await screen.findByText("No leads match these filters.")).toBeInTheDocument();
});

test("says when the leads can't be loaded", async () => {
  serve({ "GET /leads": [500, { error: "the leads couldn't be read" }] });
  open("/leads");
  expect(await screen.findByRole("alert")).toHaveTextContent("the leads couldn't be read");
});

test("anyone else is told it's for staff, and no leads are requested", async () => {
  const calls = serve({ "GET /me": [403, { error: "only staff can use this" }] });
  open("/leads");
  expect(await screen.findByRole("heading", { name: "Staff only" })).toBeInTheDocument();
  expect(calls).toEqual(["GET /me"]);
});

test("assigns and moves a lead, and shows the history", async () => {
  let changes: LeadChange[] = [];
  const calls = serve({
    "GET /leads/l1": () => [200, lead],
    "GET /leads/l1/history": () => [200, { changes }],
    "POST /leads/l1/owner": () => {
      changes = [
        {
          field: "owner",
          from: "",
          to: "me@example.com",
          reason: "",
          actor: "me@example.com",
          changed_at: "2026-12-12T11:00:00Z",
        },
      ];
      return [200, lead];
    },
    "POST /leads/l1/stage": [409, { error: "the lead can't move to that stage" }],
  });
  open("/leads/l1");
  fireEvent.click(await screen.findByRole("button", { name: "Assign to me" }));
  expect(await screen.findByText("Assigned to me@example.com")).toBeInTheDocument();
  expect(calls).toContain('POST /leads/l1/owner {"owner":"me@example.com"}');

  expect(screen.getByRole("textbox", { name: "Reason (optional)" })).not.toBeRequired();
  choose("New stage", "declined");
  const reason = screen.getByRole("textbox", { name: "Reason" });
  expect(reason).toBeRequired();
  fireEvent.change(reason, { target: { value: "Too expensive" } });
  fireEvent.click(screen.getByRole("button", { name: "Move" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("the lead can't move to that stage");
  expect(calls).toContain('POST /leads/l1/stage {"stage":"declined","reason":"Too expensive"}');
  expect(reason).toHaveValue("Too expensive"); // kept, to try again
});

test("a won lead can't move, and an unknown one isn't found", async () => {
  serve({
    "GET /leads/l1": [200, { ...lead, stage: "won", next_stages: [] }],
    "GET /leads/l1/history": [200, { changes: [] }],
    "GET /leads/l2": [404, { error: "no such lead" }],
    "GET /leads/l2/history": [404, { error: "no such lead" }],
  });
  const { unmount } = open("/leads/l1");
  expect(await screen.findByText("This lead is won, which is final.")).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Move" })).not.toBeInTheDocument();
  unmount();
  open("/leads/l2");
  expect(await screen.findByRole("heading", { name: "Lead not found" })).toBeInTheDocument();
});
