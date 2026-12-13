// Gemini Flash-Lite on the free tier, the only model the agents call.
import { join } from "node:path";
import { ChatGoogleGenerativeAI } from "@langchain/google-genai";
import type { BaseMessageLike } from "@langchain/core/messages";
import type { z } from "zod";
import { Budget, DailyLimitError } from "./budget.ts";

/** Flash-Lite models with a free tier. Check the pricing page before adding one. */
export const freeModels = ["gemini-3.5-flash-lite", "gemini-3.1-flash-lite"] as const;

/** Asks the model for an answer in the given shape. */
export type Ask = <T extends Record<string, unknown>>(
  schema: z.ZodType<T>,
  messages: BaseMessageLike[],
) => Promise<T>;

type Env = Record<string, string | undefined>;

/** Returns a function that calls Gemini within the request limits set in env. */
export function gemini(env: Env, baseUrl?: string): { model: string; ask: Ask } {
  const apiKey = env.GEMINI_API_KEY;
  if (!apiKey) throw new Error("AGENT_MODEL=gemini needs GEMINI_API_KEY (see agents/README.md)");
  const model = env.GEMINI_MODEL || freeModels[0];
  if (!(freeModels as readonly string[]).includes(model)) {
    throw new Error(`GEMINI_MODEL must be a free Flash-Lite model: ${freeModels.join(", ")}`);
  }
  const budget = new Budget({
    dir: env.AGENT_DATA_DIR || join(import.meta.dirname, "../../.data"),
    perMinute: limit(env, "GEMINI_MAX_PER_MINUTE", 10),
    perDay: limit(env, "GEMINI_MAX_PER_DAY", 200),
  });
  // No retries inside the client: they would go around the budget.
  const chat = new ChatGoogleGenerativeAI({
    model,
    apiKey,
    baseUrl,
    temperature: 0,
    maxRetries: 0,
  });

  return {
    model,
    ask: async (schema, messages) => {
      await budget.take();
      try {
        const answer = await chat
          .withStructuredOutput(schema)
          .invoke(messages, { signal: AbortSignal.timeout(60_000) });
        return schema.parse(answer);
      } catch (err) {
        // The client's own message can repeat the request, so only its status is kept.
        const status = (err as { status?: number }).status;
        if (status === 429) {
          throw new DailyLimitError("Gemini says its free limit is reached; try again later", {
            cause: err,
          });
        }
        if (status === 400 || status === 401 || status === 403 || status === 404) {
          throw new SetupError(`Gemini refused the request (${status}): check the key and model`, {
            cause: err,
          });
        }
        throw new Error(status ? `Gemini answered ${status}` : "Gemini gave no usable answer", {
          cause: err,
        });
      }
    },
  };
}

/** Every request would fail the same way, so a run should stop. */
export class SetupError extends Error {}

function limit(env: Env, name: string, fallback: number): number {
  const value = env[name] ? Number(env[name]) : fallback;
  if (!Number.isInteger(value) || value < 1)
    throw new Error(`${name} must be a whole number above 0`);
  return value;
}
