import { Link, useParams } from "react-router";
import type { AgentInfo } from "@/api/client";
import { ChatBox } from "@/components/ChatBox";
import { InputForm } from "@/components/InputForm";
import { useAgents } from "@/hooks/useAgents";
import { Thread } from "@/components/Thread";
import { SessionUsage } from "@/components/Usage";
import { useRuns } from "@/hooks/useRuns";
import { isChat } from "@/schema";

export function AgentPage() {
  const { name = "" } = useParams();
  const agent = useAgents().find((a) => a.name === name);
  if (!agent) {
    return (
      <section>
        <h1>No agent named {name}</h1>
        <Link to="/">Pick another agent</Link>
      </section>
    );
  }
  // A new key for each agent: switching agent starts a new thread.
  return <Conversation key={agent.name} agent={agent} />;
}

function Conversation({ agent }: { agent: AgentInfo }) {
  const { turns, usage, running, run, stop, clear } = useRuns(agent.name);
  const chat = isChat(agent.input);

  return (
    <section className="conversation">
      <header className="agent-header">
        <div>
          <h1>{agent.name}</h1>
          <p className="muted">{agent.description}</p>
          <SessionUsage usage={usage} />
        </div>
        {turns.length > 0 && (
          <button type="button" onClick={clear}>
            New thread
          </button>
        )}
      </header>
      {!chat && (
        <InputForm
          input={agent.input}
          running={running}
          onRun={(input) => void run(input, summary(input))}
          onStop={stop}
        />
      )}
      <Thread agent={agent.name} turns={turns} chat={chat} />
      {chat && (
        <ChatBox
          message={agent.input.properties!.message!}
          running={running}
          onSend={(text) => void run({ message: text }, text)}
          onStop={stop}
        />
      )}
    </section>
  );
}

// summary is a form's input, shown in the thread as what was asked.
function summary(input: Record<string, unknown>) {
  const fields = Object.entries(input);
  if (!fields.length) return "Run with the defaults";
  return fields
    .map(([k, v]) => `${k}: ${typeof v === "string" ? v : JSON.stringify(v)}`)
    .join("\n");
}
