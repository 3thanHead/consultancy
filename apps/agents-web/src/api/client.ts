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

// Gateway: who is signed in.

export const getMe = () => apiFetch<{ email: string }>("/me");

// Agents service.

// Schema is the part of JSON Schema the agents use to describe their input.
export interface Schema {
  type?: string;
  description?: string;
  properties?: Record<string, Schema>;
  required?: string[];
  items?: Schema;
  enum?: unknown[];
  minimum?: number;
  maximum?: number;
  minLength?: number;
  maxLength?: number;
  maxItems?: number;
  // The agent marks options most runs don't need; the form folds them away.
  "x-advanced"?: boolean;
}

export interface AgentInfo {
  name: string;
  description: string;
  input: Schema;
}

export const listAgents = () => apiFetch<{ agents: AgentInfo[] }>("/agents").then((r) => r.agents);

// fileURL is where the agents service serves a file an agent kept, such as
// a picture from the image agent, by its storage key.
export const fileURL = (key: string) =>
  `/api/v1/agents/files/${key.split("/").map(encodeURIComponent).join("/")}`;

// Estimate is what a session's tokens would cost on a hosted model, in US
// dollars, at its price per million tokens.
export interface Estimate {
  model: string;
  input_per_million: number;
  output_per_million: number;
  usd: number;
}

// Usage is what a session has used so far, after a model call: model is
// the model it ran on (AGENTS_MODEL), and estimates what the same tokens
// would cost on each hosted model.
export interface Usage {
  session: string;
  model: string;
  input_tokens: number;
  output_tokens: number;
  total_tokens: number;
  model_calls: number;
  estimates: Estimate[];
}

// RunEvent is one step of a run, as the agents service streams it.
export type RunEvent =
  | { type: "thinking"; text: string }
  | { type: "answer"; text: string }
  | { type: "tool_call"; tool: string; args: unknown }
  | { type: "tool_result"; tool: string; error?: string; note?: string }
  | { type: "usage"; usage: Usage }
  | { type: "output"; output: unknown }
  | { type: "error"; error: string };

// runAgent runs the named agent on input, and calls onEvent with each step
// as it happens. A session (a thread's id) adds the run's tokens to the
// thread's. It rejects with an ApiError when the run is refused (bad input,
// no such agent); a run that fails once started ends with an "error" event
// instead.
export async function runAgent(
  name: string,
  input: unknown,
  onEvent: (e: RunEvent) => void,
  signal?: AbortSignal,
  session?: string,
): Promise<void> {
  const query = new URLSearchParams({ stream: "events" });
  if (session) query.set("session", session);
  const res = await fetch(`/api/v1/agents/${encodeURIComponent(name)}/runs?${query}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
    signal,
  });
  if (!res.ok) {
    throw new ApiError(res.status, errorIn(await res.text()) ?? `The run failed: ${res.status}`);
  }
  if (!res.body) throw new ApiError(res.status, "The run sent nothing back.");

  // One JSON event a line; a read can end partway through a line.
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let pending = "";
  const emit = (line: string) => {
    if (line.trim()) onEvent(JSON.parse(line) as RunEvent);
  };
  for (;;) {
    const { value, done } = await reader.read();
    if (done) break;
    pending += decoder.decode(value, { stream: true });
    const lines = pending.split("\n");
    pending = lines.pop()!;
    lines.forEach(emit);
  }
  emit(pending + decoder.decode());
}
