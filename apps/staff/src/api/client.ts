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
  const text = await res.text();
  if (!res.ok) {
    throw new ApiError(
      res.status,
      errorIn(text) ?? `${init?.method ?? "GET"} ${path} failed: ${res.status}`,
    );
  }

  // 204 / empty bodies are valid successes; don't try to parse them.
  return (text ? JSON.parse(text) : undefined) as T;
}

// The services say what went wrong as {"error": "..."}.
function errorIn(text: string): string | undefined {
  try {
    const body = JSON.parse(text) as { error?: unknown } | null;
    return typeof body?.error === "string" ? body.error : undefined;
  } catch {
    return undefined;
  }
}

const post = <T>(path: string, body: unknown) =>
  apiFetch<T>(path, { method: "POST", body: JSON.stringify(body) });

// Gateway: who is signed in.

export const getMe = () => apiFetch<{ email: string }>("/me");

// Lead service.

export interface Lead {
  id: string;
  source: string;
  stage: string;
  owner: string; // an email, or "" for nobody
  company?: { name: string; domain?: string };
  contact?: { name: string; email?: string; phone?: string };
  notes: string;
  created_at: string;
  next_stages: string[];
}

export interface LeadChange {
  field: "stage" | "owner";
  from: string;
  to: string;
  reason: string;
  actor: string;
  changed_at: string;
}

const leadPath = (id: string) => `/leads/${encodeURIComponent(id)}`;

// The most the service returns at once.
export const LEADS_LIMIT = 200;

// filters can hold source, stage, owner ("none" for nobody) and q.
export function listLeads(filters: URLSearchParams) {
  const query = new URLSearchParams(filters);
  query.set("limit", String(LEADS_LIMIT));
  return apiFetch<{ leads: Lead[] }>(`/leads?${query}`).then((r) => r.leads);
}

export const listOwners = () =>
  apiFetch<{ owners: string[] }>("/leads/owners").then((r) => r.owners);

export const getLead = (id: string) => apiFetch<Lead>(leadPath(id));

export const getLeadHistory = (id: string) =>
  apiFetch<{ changes: LeadChange[] }>(`${leadPath(id)}/history`).then((r) => r.changes);

export const moveLead = (id: string, stage: string, reason: string) =>
  post<Lead>(`${leadPath(id)}/stage`, { stage, reason });

export const assignLead = (id: string, owner: string) =>
  post<Lead>(`${leadPath(id)}/owner`, { owner });
