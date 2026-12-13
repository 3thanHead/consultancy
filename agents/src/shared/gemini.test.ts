import { createServer, type IncomingHttpHeaders, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, expect, test } from "vitest";
import { z } from "zod";
import { DailyLimitError } from "./budget.ts";
import { gemini, SetupError } from "./gemini.ts";

// A local server stands in for Google: tests never call Gemini.
let server: Server;
let dir: string;
let status: number;
let answer: string;
let seen: { url: string; headers: IncomingHttpHeaders; body: string }[];

beforeEach(async () => {
  dir = await mkdtemp(join(tmpdir(), "gemini-"));
  status = 200;
  answer = '{"fit": 70}';
  seen = [];
  server = createServer(async (req, res) => {
    let body = "";
    for await (const chunk of req) body += chunk;
    seen.push({ url: req.url ?? "", headers: req.headers, body });
    res.writeHead(status, { "Content-Type": "application/json" });
    res.end(
      JSON.stringify(
        status === 200
          ? {
              candidates: [
                {
                  content: { role: "model", parts: [{ text: answer }] },
                  finishReason: "STOP",
                  index: 0,
                },
              ],
            }
          : { error: { code: status, message: "no" } },
      ),
    );
  });
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
});
afterEach(async () => {
  await new Promise((done) => server.close(done));
  await rm(dir, { recursive: true });
});

const schema = z.object({ fit: z.number() });
const connect = (env: Record<string, string> = {}) =>
  gemini(
    { GEMINI_API_KEY: "test-key", AGENT_DATA_DIR: dir, ...env },
    `http://127.0.0.1:${(server.address() as AddressInfo).port}`,
  );

test("asks Flash-Lite for the given shape, with the key in a header", async () => {
  expect(await connect().ask(schema, [["human", "hello"]])).toEqual({ fit: 70 });
  expect(seen).toHaveLength(1);
  expect(seen[0]!.url).toContain("/models/gemini-3.5-flash-lite:generateContent");
  expect(seen[0]!.url).not.toContain("test-key");
  expect(seen[0]!.headers["x-goog-api-key"]).toBe("test-key");
  const { generationConfig } = JSON.parse(seen[0]!.body);
  expect(generationConfig.responseMimeType).toBe("application/json");
  expect(generationConfig.responseSchema.properties.fit.type).toBe("number");
});

test("refuses models that aren't free Flash-Lite ones, and a missing key", () => {
  expect(() => connect({ GEMINI_MODEL: "gemini-3.1-pro" })).toThrow("free Flash-Lite");
  expect(() => gemini({})).toThrow("GEMINI_API_KEY");
  expect(() => connect({ GEMINI_MAX_PER_DAY: "lots" })).toThrow("GEMINI_MAX_PER_DAY");
});

test("sends nothing once the day's requests are used", async () => {
  const { ask } = connect({ GEMINI_MAX_PER_DAY: "1" });
  await ask(schema, [["human", "one"]]);
  await expect(ask(schema, [["human", "two"]])).rejects.toThrow(DailyLimitError);
  expect(seen).toHaveLength(1);
});

test("doesn't retry on its own, and says when the run should stop", async () => {
  const { ask } = connect();
  status = 429;
  await expect(ask(schema, [["human", "hi"]])).rejects.toThrow(DailyLimitError);
  status = 403;
  await expect(ask(schema, [["human", "hi"]])).rejects.toThrow(SetupError);
  status = 500;
  await expect(ask(schema, [["human", "hi"]])).rejects.toThrow("Gemini answered 500");
  expect(seen).toHaveLength(3);
});

test("rejects an answer in another shape", async () => {
  answer = '{"fit": "high"}';
  await expect(connect().ask(schema, [["human", "hi"]])).rejects.toThrow("no usable answer");
});
