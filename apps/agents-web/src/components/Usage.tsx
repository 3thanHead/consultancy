import type { Estimate, Usage } from "@/api/client";

const count = new Intl.NumberFormat("en-US");

// tokens is a count of tokens, such as "12,345 tokens".
export const tokens = (n: number) => `${count.format(n)} ${n === 1 ? "token" : "tokens"}`;

// usd is a cost that can be a tiny fraction of a cent: "$0.00045", "$0.12",
// "$3.40".
export function usd(n: number): string {
  if (n === 0) return "$0";
  const digits =
    n < 0.01
      ? { maximumSignificantDigits: 2 }
      : { minimumFractionDigits: 2, maximumFractionDigits: 2 };
  return new Intl.NumberFormat("en-US", { style: "currency", currency: "USD", ...digits }).format(
    n,
  );
}

// modelName drops the provider: "openai/gpt-6-luna" is "gpt-6-luna".
const modelName = (setting: string) => setting.split("/").pop() ?? setting;

const price = (e: Estimate) =>
  `${usd(e.input_per_million)} per 1M input tokens, ${usd(e.output_per_million)} per 1M output`;

// SessionUsage is the thread's tokens so far, the model it ran on, and what
// the same tokens would cost on each hosted model.
export function SessionUsage({ usage }: { usage?: Usage }) {
  return (
    <p className="usage" role="status" aria-label="Session usage">
      {usage ? (
        <>
          <strong>{tokens(usage.total_tokens)}</strong> this session
          <span className="muted">
            {" "}
            ({count.format(usage.input_tokens)} in, {count.format(usage.output_tokens)} out,{" "}
            {usage.model_calls} model {usage.model_calls === 1 ? "call" : "calls"} on{" "}
            {modelName(usage.model)})
          </span>
          {usage.estimates.map((e) => (
            <span key={e.model} className="estimate" title={price(e)}>
              About {usd(e.usd)} on {modelName(e.model)}
            </span>
          ))}
        </>
      ) : (
        <span className="muted">No tokens used yet this session</span>
      )}
    </p>
  );
}

// RunUsage is what one run used: its tokens since the run before it.
export function RunUsage({ usage, before }: { usage: Usage; before?: Usage }) {
  const used = usage.total_tokens - (before?.total_tokens ?? 0);
  return <p className="muted run-usage">This run used {tokens(used)}</p>;
}
