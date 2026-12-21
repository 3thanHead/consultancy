import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError, runAgent, type RunEvent } from "@/api/client";

// Turn is one run in a thread: what was asked, and what the agent did.
export interface Turn {
  id: number;
  asked: string;
  events: RunEvent[];
  running: boolean;
  failed?: string;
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
// the agent doesn't see the earlier ones.
export function useRuns(agent: string) {
  const [turns, setTurns] = useState<Turn[]>([]);
  const abort = useRef<AbortController | null>(null);
  const nextId = useRef(0);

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
          (e) => update((t) => ({ ...t, events: addEvent(t.events, e) })),
          controller.signal,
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
    setTurns([]);
  }, []);

  return { turns, running: turns.some((t) => t.running), run, stop, clear };
}
