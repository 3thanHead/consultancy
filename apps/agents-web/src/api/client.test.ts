import { afterEach, vi } from "vitest";
import { apiFetch, ApiError, runAgent, type RunEvent } from "./client";

afterEach(() => vi.restoreAllMocks());

const mockFetch = (res: Response) => vi.spyOn(globalThis, "fetch").mockResolvedValue(res);

test("preserves Headers-instance headers and skips Content-Type without a body", async () => {
  const spy = mockFetch(new Response("{}", { status: 200 }));
  await apiFetch("/workflows", { headers: new Headers({ Authorization: "Bearer t" }) });

  const headers = spy.mock.calls[0]![1]!.headers as Headers;
  expect(headers.get("Authorization")).toBe("Bearer t");
  expect(headers.has("Content-Type")).toBe(false);
});

test("sets JSON Content-Type when sending a body", async () => {
  const spy = mockFetch(new Response("{}", { status: 200 }));
  await apiFetch("/workflows", { method: "POST", body: JSON.stringify({ a: 1 }) });

  const headers = spy.mock.calls[0]![1]!.headers as Headers;
  expect(headers.get("Content-Type")).toBe("application/json");
});

test("resolves undefined for 204 No Content", async () => {
  mockFetch(new Response(null, { status: 204 }));
  await expect(apiFetch("/workflows/1", { method: "DELETE" })).resolves.toBeUndefined();
});

test("throws ApiError on non-2xx", async () => {
  mockFetch(new Response("nope", { status: 500 }));
  await expect(apiFetch("/workflows")).rejects.toBeInstanceOf(ApiError);
});

test("an error carries what the service said", async () => {
  mockFetch(new Response('{"error":"a reason is required"}', { status: 400 }));
  await expect(apiFetch("/leads")).rejects.toMatchObject({
    status: 400,
    message: "a reason is required",
  });
});

// stream returns a streamed response that sends chunks one at a time.
function stream(chunks: string[], status = 200) {
  const bytes = new TextEncoder();
  const body = new ReadableStream<Uint8Array>({
    start(c) {
      chunks.forEach((chunk) => c.enqueue(bytes.encode(chunk)));
      c.close();
    },
  });
  return new Response(body, { status, headers: { "Content-Type": "application/x-ndjson" } });
}

test("runAgent streams each event, even when a line is split across reads", async () => {
  const spy = mockFetch(
    stream([
      '{"type":"answer","text":"Hel',
      'lo"}\n{"type":"tool_call","tool":"search_web","args":{"q":"x"}}\n',
      '{"type":"output","output":{"reply":"Hello"}}',
    ]),
  );
  const events: RunEvent[] = [];
  await runAgent("hel lo", { message: "hi" }, (e) => events.push(e));

  expect(events).toEqual([
    { type: "answer", text: "Hello" },
    { type: "tool_call", tool: "search_web", args: { q: "x" } },
    { type: "output", output: { reply: "Hello" } },
  ]);
  const [url, init] = spy.mock.calls[0]!;
  expect(url).toBe("/api/v1/agents/hel%20lo/runs?stream=events");
  expect(init?.method).toBe("POST");
  expect(init?.body).toBe('{"message":"hi"}');
});

test("runAgent rejects a refused run with what the service said", async () => {
  mockFetch(new Response('{"error":"message must be 1 to 10000 characters"}', { status: 400 }));
  await expect(runAgent("hello", { message: "" }, () => {})).rejects.toMatchObject({
    status: 400,
    message: "message must be 1 to 10000 characters",
  });
});

test("runAgent names the session the run is part of", async () => {
  const spy = mockFetch(stream(['{"type":"output","output":{}}\n']));
  await runAgent("hello", { message: "hi" }, () => {}, undefined, "thread-0001");
  expect(spy.mock.calls[0]![0]).toBe("/api/v1/agents/hello/runs?stream=events&session=thread-0001");
});
