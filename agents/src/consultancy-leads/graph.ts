// The agent as a graph of fixed steps. The model is used in one of them,
// assess, and can't choose what happens next.
//
//   next -> known -> read -> assess -> check -> save -> next
//
// Each step can also go back to next, when the company is finished, and next
// ends the run after the last company.
import { Annotation, END, START, StateGraph } from "@langchain/langgraph";
import { DailyLimitError } from "../shared/budget.ts";
import { SetupError } from "../shared/gemini.ts";
import type { Page, WebsiteReader } from "../shared/website.ts";
import { checkedEvidence, type Assess, type Assessment } from "./assess.ts";
import type { Company } from "./companies.ts";
import { leadNotes, type Leads } from "./leads.ts";

export interface Result {
  company: Company;
  outcome: "good fit" | "not a fit" | "already a lead" | "skipped";
  detail: string;
  assessment?: Assessment;
}

export interface Tools {
  reader: WebsiteReader;
  assess: Assess;
  model: string;
  minFit: number;
  /** Where good fits are saved. Without it, the run only reports them. */
  leads?: Leads;
}

const State = Annotation.Root({
  waiting: Annotation<Company[]>,
  company: Annotation<Company | undefined>,
  pages: Annotation<Page[]>,
  assessment: Annotation<Assessment | undefined>,
  /** Why the run ended before the last company. */
  stopped: Annotation<string | undefined>,
  results: Annotation<Result[]>({ reducer: (all, more) => all.concat(more), default: () => [] }),
});
type State = typeof State.State;

const reason = (err: unknown) => (err instanceof Error ? err.message : String(err));

export function leadsGraph({ reader, assess, model, minFit, leads }: Tools) {
  // Reports on the current company, which finishes it.
  const finish = (state: State, outcome: Result["outcome"], detail: string) => ({
    results: [{ company: state.company!, outcome, detail, assessment: state.assessment }],
    company: undefined,
  });
  const unlessFinished = (step: "read" | "assess" | "check" | "save") => (state: State) => {
    if (state.stopped) return END;
    return state.company ? step : "next";
  };

  return new StateGraph(State)
    .addNode("next", ({ waiting }) => ({
      company: waiting[0],
      waiting: waiting.slice(1),
      pages: [],
      assessment: undefined,
    }))
    .addNode("known", async (state) => {
      if (leads && (await leads.isKnown(state.company!.domain))) {
        return finish(state, "already a lead", "on the lead dashboard");
      }
      return {};
    })
    .addNode("read", async (state) => {
      try {
        const pages = await reader.read(state.company!.domain);
        if (!pages.some((page) => page.text)) throw new Error("no text on its pages");
        return { pages };
      } catch (err) {
        return finish(state, "skipped", `can't read the website: ${reason(err)}`);
      }
    })
    .addNode("assess", async (state) => {
      try {
        return { assessment: await assess(state.company!, state.pages) };
      } catch (err) {
        if (err instanceof DailyLimitError || err instanceof SetupError) {
          return { stopped: reason(err), waiting: [state.company!, ...state.waiting] };
        }
        return finish(state, "skipped", reason(err));
      }
    })
    .addNode("check", (state) => {
      const found = state.assessment!;
      const evidence = checkedEvidence(found.evidence, state.pages);
      const checked = { ...state, assessment: { ...found, evidence } };
      if (found.fit < minFit) return finish(checked, "not a fit", `fit ${found.fit}/100`);
      if (!evidence.length) return finish(checked, "not a fit", "no evidence on its website");
      return { assessment: checked.assessment };
    })
    .addNode("save", async (state) => {
      const found = state.assessment!;
      if (leads) {
        const urls = state.pages.map((page) => page.url);
        await leads.add(state.company!, leadNotes(found, model, urls));
      }
      return finish(state, "good fit", `fit ${found.fit}/100${leads ? ", saved" : ""}`);
    })
    .addEdge(START, "next")
    .addConditionalEdges("next", (state) => (state.company ? "known" : END), ["known", END])
    .addConditionalEdges("known", unlessFinished("read"), ["read", "next", END])
    .addConditionalEdges("read", unlessFinished("assess"), ["assess", "next", END])
    .addConditionalEdges("assess", unlessFinished("check"), ["check", "next", END])
    .addConditionalEdges("check", unlessFinished("save"), ["save", "next", END])
    .addEdge("save", "next")
    .compile();
}

/** Runs the graph over the companies. */
export async function findLeads(companies: Company[], tools: Tools) {
  const steps = 6; // at most, for each company
  const { results, waiting, stopped } = await leadsGraph(tools).invoke(
    { waiting: companies },
    { recursionLimit: companies.length * steps + steps },
  );
  return { results, waiting, stopped };
}
