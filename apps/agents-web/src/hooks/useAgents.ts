import { useOutletContext } from "react-router";
import type { AgentInfo } from "@/api/client";

// useAgents returns the agents the agents service offers, in a page of Layout.
export const useAgents = () => useOutletContext<AgentInfo[]>();
