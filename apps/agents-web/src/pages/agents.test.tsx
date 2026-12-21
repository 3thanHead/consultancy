import { fireEvent, render, screen, within } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { afterEach, vi } from "vitest";
import type { AgentInfo } from "@/api/client";
import { routes } from "@/router";

afterEach(() => vi.restoreAllMocks());

const hello: AgentInfo = {
  name: "hello",
  description: "Says hello.",
  input: {
    type: "object",
    required: ["message"],
    properties: { message: { type: "string", maxLength: 10000 } },
  },
};

const leads: AgentInfo = {
  name: "leads",
  description: "Finds leads.",
  input: {
    type: "object",
    properties: {
      criteria: { type: "string", maxLength: 2000, description: "Who to look for." },
      dry_run: { type: "boolean", "x-advanced": true },
      thinking: { type: "string", enum: ["off", "low"], "x-advanced": true },
    },
  },
};

type Reply = [status: number, body: unknown] | (() => Response);

const lines = (...events: unknown[]) =>
  new Response(events.map((e) => JSON.stringify(e)).join("\n") + "\n", {
    headers: { "Content-Type": "application/x-ndjson" },
  });

// serve answers requests by "METHOD path" (without the query) and returns
// the requests made.
function serve(replies: Record<string, Reply>) {
  const all: typeof replies = {
    "GET /me": [200, { email: "me@example.com" }],
    "GET /agents": [200, { agents: [hello, leads] }],
    ...replies,
  };
  const calls: string[] = [];
  vi.spyOn(globalThis, "fetch").mockImplementation((input, init) => {
    const url = String(input).replace("/api/v1", "");
    const method = init?.method ?? "GET";
    calls.push(`${method} ${url}${init?.body ? ` ${String(init.body)}` : ""}`);
    const reply = all[`${method} ${url.split("?")[0]}`] ?? [500, {}];
    if (typeof reply === "function") return Promise.resolve(reply());
    const [status, body] = reply;
    return Promise.resolve(new Response(JSON.stringify(body), { status }));
  });
  return calls;
}

const open = (path: string) =>
  render(<RouterProvider router={createMemoryRouter(routes, { initialEntries: [path] })} />);

const thread = () => screen.getByRole("list", { name: "Conversation" });

test("lists the agents to pick from", async () => {
  serve({});
  open("/");
  const nav = await screen.findByRole("navigation", { name: "Agents" });
  expect(await within(nav).findByRole("link", { name: /hello/ })).toHaveAttribute("href", "/hello");
  expect(within(nav).getByRole("link", { name: /leads/ })).toHaveTextContent("Finds leads.");
  expect(screen.getByText("me@example.com")).toBeInTheDocument();
});

test("chats with an agent that takes a message", async () => {
  const calls = serve({
    "POST /agents/hello/runs": () =>
      lines(
        { type: "thinking", text: "Greet " },
        { type: "thinking", text: "them." },
        { type: "answer", text: "Hello, " },
        { type: "answer", text: "Ada!" },
        { type: "output", output: { reply: "Hello, Ada!" } },
      ),
  });
  open("/hello");
  const box = await screen.findByRole("textbox", { name: "Message" });
  fireEvent.change(box, { target: { value: " I'm Ada " } });
  fireEvent.keyDown(box, { key: "Enter" });

  expect(await within(thread()).findByText("Hello, Ada!")).toBeInTheDocument();
  expect(within(thread()).getByText("I'm Ada")).toBeInTheDocument();
  expect(within(thread()).getByText("Greet them.")).toBeInTheDocument();
  // The reply was streamed, so the output isn't shown again.
  expect(within(thread()).getAllByText("Hello, Ada!")).toHaveLength(1);
  expect(box).toHaveValue("");
  expect(calls).toContain(`POST /agents/hello/runs?stream=events {"message":"I'm Ada"}`);
});

test("runs an agent from a form built from its input", async () => {
  const calls = serve({
    "POST /agents/leads/runs": () =>
      lines(
        { type: "tool_call", tool: "search_web", args: { query: "plumbers" } },
        { type: "tool_result", tool: "read_website", error: "the page answered 403" },
        { type: "tool_result", tool: "read_website", note: "read acme.test: online booking no" },
        { type: "tool_result", tool: "pass_company" },
        { type: "output", output: { leads: [], summary: "Found nothing." } },
      ),
  });
  open("/leads");
  const form = await screen.findByRole("form", { name: "Input" });
  expect(within(form).getByText("Who to look for.")).toBeInTheDocument();
  fireEvent.change(within(form).getByRole("textbox", { name: "Criteria" }), {
    target: { value: "Plumbers" },
  });
  fireEvent.click(within(form).getByRole("checkbox", { name: "Dry run" }));
  fireEvent.change(within(form).getByRole("combobox", { name: "Thinking" }), {
    target: { value: "low" },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Run" }));

  expect(await within(thread()).findByText("Found nothing.")).toBeInTheDocument();
  expect(within(thread()).getByText("No leads saved.")).toBeInTheDocument();
  // The whole output is there, folded under Details.
  expect(within(thread()).getByText("Details").closest("details")).not.toHaveAttribute("open");
  expect(within(thread()).getByText("search_web")).toBeInTheDocument();
  expect(within(thread()).getByText(/failed: the page answered 403/)).toBeInTheDocument();
  // A read that worked shows its note; a result with no note shows nothing.
  expect(within(thread()).getByText(/: read acme.test: online booking no/)).toBeInTheDocument();
  expect(within(thread()).queryByText("pass_company")).not.toBeInTheDocument();
  expect(calls).toContain(
    `POST /agents/leads/runs?stream=events {"criteria":"Plumbers","dry_run":true,"thinking":"low"}`,
  );
});

test("switching agent starts a new thread", async () => {
  serve({ "POST /agents/hello/runs": () => lines({ type: "output", output: { reply: "Hi!" } }) });
  open("/hello");
  fireEvent.change(await screen.findByRole("textbox", { name: "Message" }), {
    target: { value: "hi" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  expect(await within(thread()).findByText("Hi!")).toBeInTheDocument();

  fireEvent.click(screen.getByRole("link", { name: /leads/ }));
  expect(await screen.findByRole("heading", { name: "leads" })).toBeInTheDocument();
  fireEvent.click(screen.getByRole("link", { name: /hello/ }));
  expect(await screen.findByRole("textbox", { name: "Message" })).toBeInTheDocument();
  expect(screen.queryByRole("list", { name: "Conversation" })).not.toBeInTheDocument();
});

test("a refused or failed run says why", async () => {
  let n = 0;
  serve({
    "POST /agents/hello/runs": () =>
      ++n === 1
        ? new Response('{"error":"no agent named hello"}', { status: 404 })
        : lines(
            { type: "answer", text: "Hal" },
            { type: "error", error: "the agent couldn't finish the run" },
          ),
  });
  open("/hello");
  const box = await screen.findByRole("textbox", { name: "Message" });
  for (const text of ["one", "two"]) {
    fireEvent.change(box, { target: { value: text } });
    fireEvent.click(await screen.findByRole("button", { name: "Send" }));
    await within(thread()).findByText(text);
  }
  const alerts = await within(thread()).findAllByRole("alert");
  expect(alerts.map((a) => a.textContent)).toEqual([
    "no agent named hello",
    "the agent couldn't finish the run",
  ]);
});

test("anyone else is told it's for staff, and no agents are requested", async () => {
  const calls = serve({ "GET /me": [403, { error: "only staff can use this" }] });
  open("/hello");
  expect(await screen.findByRole("heading", { name: "Staff only" })).toBeInTheDocument();
  expect(calls).toEqual(["GET /me"]);
});

test("an unknown agent says so", async () => {
  serve({});
  open("/nope");
  expect(await screen.findByRole("heading", { name: "No agent named nope" })).toBeInTheDocument();
});

test("the leads form shows what most runs need, with the rest under More options", async () => {
  serve({});
  open("/leads");
  const form = await screen.findByRole("form", { name: "Input" });
  const more = within(form).getByText("More options").closest("details")!;
  expect(more).not.toHaveAttribute("open");
  expect(within(more).getByRole("checkbox", { name: "Dry run" })).toBeInTheDocument();
  expect(within(more).getByRole("combobox", { name: "Thinking" })).toBeInTheDocument();
  expect(within(more).queryByRole("textbox", { name: "Criteria" })).not.toBeInTheDocument();
  expect(within(form).getByRole("textbox", { name: "Criteria" })).toBeInTheDocument();
});

test("a run's result lists what it found, briefly", async () => {
  serve({
    "POST /agents/leads/runs": () =>
      lines(
        { type: "answer", text: "Searched plumbers in Boise; read 3 sites; saved 1 lead." },
        {
          type: "output",
          output: {
            summary: "Searched plumbers in Boise; read 3 sites; saved 1 lead.",
            stopped: "the run used its model budget",
            leads: [
              {
                name: "Acme Plumbing",
                website: "https://acme.test",
                service: "Customer portals",
                outcome: "added",
              },
              {
                name: "Sneaky",
                website: "javascript:alert(1)",
                service: "Custom business apps",
                outcome: "candidate",
              },
            ],
            passed_over: [{ name: "Big Co", reason: "online booking" }],
          },
        },
      ),
  });
  open("/leads");
  fireEvent.click(
    within(await screen.findByRole("form", { name: "Input" })).getByRole("button", { name: "Run" }),
  );

  const found = await within(thread()).findByRole("list", { name: "Leads" });
  const [acme, sneaky] = within(found).getAllByRole("listitem");
  expect(acme).toHaveTextContent("Acme Plumbing · Customer portals · https://acme.test");
  expect(within(acme!).getByRole("link")).toHaveAttribute("href", "https://acme.test");
  expect(sneaky).toHaveTextContent("(dry run, not saved)");
  expect(within(sneaky!).queryByRole("link")).not.toBeInTheDocument();
  expect(
    within(thread()).getByText("Stopped early: the run used its model budget"),
  ).toBeInTheDocument();
  // The answer already said the summary, so it isn't repeated.
  expect(within(thread()).getAllByText(/saved 1 lead\./, { selector: "p" })).toHaveLength(1);
});
