import { afterEach, vi } from "vitest";
import { apiFetch, ApiError, intakeFieldErrors, submitIntake } from "./client";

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

test("keeps an error response's JSON body", async () => {
  mockFetch(new Response('{"error":"bad","fields":{"email":"Enter an email."}}', { status: 400 }));
  const err = await apiFetch("/intake", { method: "POST", body: "{}" }).catch((e: unknown) => e);
  expect(err).toBeInstanceOf(ApiError);
  expect((err as ApiError).body).toEqual({ error: "bad", fields: { email: "Enter an email." } });
  expect(intakeFieldErrors(err)).toEqual({ email: "Enter an email." });
});

test("an error response that isn't JSON has no body", async () => {
  mockFetch(new Response("<html>bad gateway</html>", { status: 502 }));
  const err = await apiFetch("/intake").catch((e: unknown) => e);
  expect((err as ApiError).status).toBe(502);
  expect((err as ApiError).body).toBeUndefined();
  expect(intakeFieldErrors(err)).toBeNull();
});

test("submitIntake posts the form as JSON to /api/v1/intake", async () => {
  const spy = mockFetch(new Response('{"status":"received"}', { status: 202 }));
  const request = {
    name: "Ana",
    email: "ana@acme.example",
    company: "Acme",
    website: "",
    phone: "",
    workflow: "Vendor forms",
    nickname: "",
  };
  await expect(submitIntake(request)).resolves.toEqual({ status: "received" });
  expect(spy.mock.calls[0]![0]).toBe("/api/v1/intake");
  expect(spy.mock.calls[0]![1]!.method).toBe("POST");
  expect(JSON.parse(spy.mock.calls[0]![1]!.body as string)).toEqual(request);
});
