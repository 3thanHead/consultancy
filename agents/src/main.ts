// Runs one agent: node src/main.ts <agent> [options]
// To add an agent, give it a folder here and a line in `agents`.
import { run as consultancyLeads } from "./consultancy-leads/index.ts";

const agents: Record<string, (args: string[]) => Promise<void>> = {
  "consultancy-leads": consultancyLeads,
};

const [name = "", ...args] = process.argv.slice(2);
const agent = Object.hasOwn(agents, name) ? agents[name] : undefined;
if (!agent) {
  console.error(
    `usage: node src/main.ts <agent> [options]\nagents: ${Object.keys(agents).join(", ")}`,
  );
  process.exit(2);
}
try {
  await agent(args);
} catch (err) {
  console.error(`${name}: ${err instanceof Error ? err.message : String(err)}`);
  process.exitCode = 1;
}
