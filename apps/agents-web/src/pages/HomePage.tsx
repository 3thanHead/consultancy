import { useAgents } from "@/hooks/useAgents";

export function HomePage() {
  const agents = useAgents();
  return (
    <section>
      <h1>Talk to an agent</h1>
      {agents.length > 0 && (
        <p>
          Pick an agent on the left. One that takes a message gets a chat; any other gets a form for
          its input.
        </p>
      )}
      <p className="muted">
        Each message is its own run: the agents don’t remember earlier messages yet.
      </p>
    </section>
  );
}
