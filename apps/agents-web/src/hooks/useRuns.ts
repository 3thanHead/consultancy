import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError, runAgent, type RunEvent, type Usage } from "@/api/client";

// Turn is one run in a thread: what was asked, and what the agent did.
export interface Turn {
  id: number;
  asked: string;
  events: RunEvent[];
  running: boolean;
  failed?: string;
  // usage is the thread's usage after this run's last model call.
  usage?: Usage;
}

// newSession is a thread's id, which the agents service adds each run's
// tokens to. randomUUID needs a secure page (https or localhost).
export function newSession(): string {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) =>
    b.toString(16).padStart(2, "0"),
  ).join("");
}

// addEvent appends e to events, joining pieces of the same text: a model
// streams its answer a few characters at a time.
export function addEvent(events: RunEvent[], e: RunEvent): RunEvent[] {
  const last = events.at(-1);
  if ((e.type === "thinking" || e.type === "answer") && last?.type === e.type && "text" in last) {
    return [...events.slice(0, -1), { type: e.type, text: last.text + e.text }];
  }
  return [...events, e];
}

// useRuns runs agent and keeps the thread of runs. Each run is separate:
// the agent doesn't see the earlier ones. The thread is one session: usage
// is its tokens so far, across its runs.
export function useRuns(agent: string) {
  const [turns, setTurns] = useState<Turn[]>([]);
  const [usage, setUsage] = useState<Usage>();
  const abort = useRef<AbortController | null>(null);
  const nextId = useRef(0);
  const session = useRef(newSession());

  // Leaving the page stops the run.
  useEffect(() => () => abort.current?.abort(), []);

  const run = useCallback(
    async (input: unknown, asked: string) => {
      const id = ++nextId.current;
      const controller = new AbortController();
      abort.current = controller;
      const update = (change: (t: Turn) => Turn) =>
        setTurns((ts) => ts.map((t) => (t.id === id ? change(t) : t)));

      setTurns((ts) => [...ts, { id, asked, events: [], running: true }]);
      try {
        await runAgent(
          agent,
          input,
          (e) => {
            if (e.type === "usage") {
              // A run left behind by New thread is still counted, but not here.
              if (e.usage.session !== session.current) return;
              setUsage(e.usage);
              update((t) => ({ ...t, usage: e.usage }));
              return;
            }
            update((t) => ({ ...t, events: addEvent(t.events, e) }));
          },
          controller.signal,
          session.current,
        );
        update((t) => ({ ...t, running: false }));
      } catch (err) {
        const failed = controller.signal.aborted
          ? "Stopped."
          : err instanceof ApiError
            ? err.message
            : "The agents service couldn’t be reached. Try again in a moment.";
        update((t) => ({ ...t, running: false, failed }));
      }
    },
    [agent],
  );

  const stop = useCallback(() => abort.current?.abort(), []);
  const clear = useCallback(() => {
    abort.current?.abort();
    session.current = newSession();
    setTurns([]);
    setUsage(undefined);
  }, []);

  return { turns, usage, running: turns.some((t) => t.running), run, stop, clear };
}
