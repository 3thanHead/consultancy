// Thin fetch wrapper for the gateway API. All requests go through /api,
// which Vite proxies to the gateway in development.

import type { IntakeField, IntakeValues } from "@/content/consultation";

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    message: string,
    // The error response's JSON body, if it had one.
    public readonly body?: unknown,
  ) {
    super(message);
  }
}

export async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  // Headers() accepts every HeadersInit shape (object, Headers, tuple array).
  const headers = new Headers(init?.headers);
  if (init?.body != null && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  const res = await fetch(`/api/v1${path}`, { ...init, headers });
  // 204 / empty bodies are valid successes; don't try to parse them.
  const text = await res.text();
  if (!res.ok) {
    let body: unknown;
    try {
      body = text ? JSON.parse(text) : undefined;
    } catch {
      body = undefined;
    }
    throw new ApiError(res.status, `${init?.method ?? "GET"} ${path} failed: ${res.status}`, body);
  }
  return (text ? JSON.parse(text) : undefined) as T;
}

export const getStatus = () => apiFetch<{ status: string }>("/status");

// The intake form's request. `nickname` is the honeypot: empty from people.
export type IntakeRequest = IntakeValues & { nickname: string };

export const submitIntake = (request: IntakeRequest) =>
  apiFetch<{ status: string }>("/intake", { method: "POST", body: JSON.stringify(request) });

// The field errors the lead service returns with a 400, if any.
export function intakeFieldErrors(err: unknown): Partial<Record<IntakeField, string>> | null {
  if (!(err instanceof ApiError) || err.status !== 400) return null;
  const fields = (err.body as { fields?: unknown } | undefined)?.fields;
  return fields && typeof fields === "object"
    ? (fields as Partial<Record<IntakeField, string>>)
    : null;
}
