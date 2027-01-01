import { useEffect, useRef } from "react";
import { fileURL, type RunEvent } from "@/api/client";
import type { Turn } from "@/hooks/useRuns";
import { RunUsage } from "@/components/Usage";

interface Props {
  agent: string;
  turns: Turn[];
  // chat is true for an agent that answers in words: its output is its
  // reply, so it isn't shown again as data.
  chat: boolean;
}

// Thread shows each run: what was asked, then the agent's thinking, the
// tools it used, its answer and its output, as they arrive, and the tokens
// each run used.
export function Thread({ agent, turns, chat }: Props) {
  const end = useRef<HTMLLIElement>(null);
  const last = turns.at(-1);
  useEffect(() => {
    end.current?.scrollIntoView?.({ block: "end" });
  }, [last?.events.length, last?.running]);

  if (!turns.length) return null;
  return (
    <ol className="thread" aria-label="Conversation" aria-live="polite">
      {turns.map((turn, i) => (
        <li key={turn.id} className="turn">
          <div className="asked">
            <span className="who">You</span>
            <p>{turn.asked}</p>
          </div>
          <div className="reply" aria-busy={turn.running}>
            <span className="who">{agent}</span>
            {turn.events.map((e, i) => (
              <Step key={i} event={e} chat={chat} answered={turn.events.some(isAnswer)} />
            ))}
            {turn.running && <p className="muted working">Working…</p>}
            {turn.usage && <RunUsage usage={turn.usage} before={usageBefore(turns, i)} />}
            {turn.failed && <p role="alert">{turn.failed}</p>}
          </div>
        </li>
      ))}
      <li ref={end} aria-hidden className="end" />
    </ol>
  );
}

const isAnswer = (e: RunEvent) => e.type === "answer";

// usageBefore is the thread's usage before turn i: after the last turn
// before it that called a model.
const usageBefore = (turns: Turn[], i: number) => turns.slice(0, i).findLast((t) => t.usage)?.usage;

function Step({ event: e, chat, answered }: { event: RunEvent; chat: boolean; answered: boolean }) {
  switch (e.type) {
    case "thinking":
      return (
        <details className="thinking">
          <summary>Thinking</summary>
          <p>{e.text}</p>
        </details>
      );
    case "answer":
      return <p className="answer">{e.text}</p>;
    case "tool_call":
      return (
        <p className="tool">
          Used <code>{e.tool}</code> <code className="args">{JSON.stringify(e.args)}</code>
        </p>
      );
    case "tool_result":
      // A tool that worked says so only when it has a note for staff.
      if (e.error)
        return (
          <p className="tool">
            <code>{e.tool}</code> failed: {e.error}
          </p>
        );
      return e.note ? (
        <p className="tool">
          <code>{e.tool}</code>: {e.note}
        </p>
      ) : null;
    case "error":
      return <p role="alert">{e.error}</p>;
    case "output": {
      const reply = replyIn(e.output);
      if (chat && reply !== undefined) return answered ? null : <p className="answer">{reply}</p>;
      return <Result output={e.output} answered={answered} />;
    }
  }
}

interface Picture {
  key?: unknown;
  width?: unknown;
  height?: unknown;
  review?: unknown;
}

interface Found {
  name?: unknown;
  website?: unknown;
  service?: unknown;
  outcome?: unknown;
}

// Result is what a run that isn't a chat produced, in short: its summary
// (unless the answer already said it), why it stopped early, and what it
// found, each by name. The whole output is folded under Details.
function Result({ output, answered }: { output: unknown; answered: boolean }) {
  const o = (output ?? {}) as {
    summary?: unknown;
    stopped?: unknown;
    leads?: unknown;
    images?: unknown;
  };
  const found = Array.isArray(o.leads) ? (o.leads as Found[]) : undefined;
  const pictures = Array.isArray(o.images)
    ? (o.images as Picture[]).filter((p) => typeof p.key === "string")
    : undefined;
  return (
    <div className="result">
      {!answered && typeof o.summary === "string" && o.summary && (
        <p className="answer">{o.summary}</p>
      )}
      {typeof o.stopped === "string" && o.stopped && (
        <p className="stopped">Stopped early: {o.stopped}</p>
      )}
      {pictures && pictures.length > 0 && (
        <ul className="pictures" aria-label="Pictures">
          {pictures.map((p, i) => (
            <li key={String(p.key)}>
              <figure>
                <a href={fileURL(String(p.key))} target="_blank" rel="noreferrer noopener">
                  <img
                    src={fileURL(String(p.key))}
                    alt={`AI-generated picture ${i + 1}`}
                    width={typeof p.width === "number" ? p.width : undefined}
                    height={typeof p.height === "number" ? p.height : undefined}
                  />
                </a>
                <figcaption>
                  AI-generated{p.review === "pending" && ", waiting for review with its post"}
                </figcaption>
              </figure>
            </li>
          ))}
        </ul>
      )}
      {found &&
        (found.length ? (
          <ul className="found" aria-label="Leads">
            {found.map((lead, i) => (
              <li key={i}>
                <strong>{String(lead.name ?? "")}</strong>
                {typeof lead.service === "string" && ` · ${lead.service}`}
                {typeof lead.website === "string" && /^https?:\/\//i.test(lead.website) && (
                  <>
                    {" · "}
                    <a href={lead.website} target="_blank" rel="noreferrer noopener">
                      {lead.website}
                    </a>
                  </>
                )}
                {lead.outcome === "candidate" && (
                  <span className="muted"> (dry run, not saved)</span>
                )}
              </li>
            ))}
          </ul>
        ) : (
          <p className="muted">No leads saved.</p>
        ))}
      <details className="output">
        <summary>Details</summary>
        <pre>{JSON.stringify(output, null, 2)}</pre>
      </details>
    </div>
  );
}

// replyIn is a chat agent's reply: its output's "reply" text.
function replyIn(output: unknown): string | undefined {
  const reply = (output as { reply?: unknown } | null)?.reply;
  return typeof reply === "string" ? reply : undefined;
}
