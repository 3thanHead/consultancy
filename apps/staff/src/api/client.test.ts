import { afterEach, vi } from "vitest";
import { apiFetch, ApiError } from "./client";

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
