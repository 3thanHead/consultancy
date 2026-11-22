// Thin fetch wrapper for the gateway API. All requests go through /api,
// which Vite proxies to the gateway in development.

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    message: string,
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
  if (!res.ok) {
    throw new ApiError(res.status, `${init?.method ?? "GET"} ${path} failed: ${res.status}`);
  }

  // 204 / empty bodies are valid successes; don't try to parse them.
  const text = await res.text();
  return (text ? JSON.parse(text) : undefined) as T;
}

export const getStatus = () => apiFetch<{ status: string }>("/status");
