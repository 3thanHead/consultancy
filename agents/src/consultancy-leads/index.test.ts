import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, expect, test } from "vitest";
import { readCompanies } from "./companies.ts";
import { run } from "./index.ts";

let dir: string;
beforeEach(async () => {
  dir = await mkdtemp(join(tmpdir(), "leads-"));
});
afterEach(() => rm(dir, { recursive: true }));

test("runs on the sample with no settings", async () => {
  const lines: string[] = [];
  await run([], {}, (line: string) => lines.push(line));
  expect(lines.join("\n")).toContain("2 good fits from 3 companies (not saved)");
});

test("won't save real companies judged by the fake model", async () => {
  await expect(run(["--companies", "x.json", "--save"], {})).rejects.toThrow("fake model");
});

test("refuses bad options", async () => {
  await expect(run(["--limit", "0"], {})).rejects.toThrow("--limit");
  await expect(run([], { AGENT_MODEL: "gpt" })).rejects.toThrow("AGENT_MODEL");
});

test("reads a company file, keeping each domain once", async () => {
  const file = join(dir, "companies.json");
  await writeFile(
    file,
    JSON.stringify([
      { name: "Acme", domain: "WWW.acme.example" },
      { name: "Acme again", domain: "acme.example" },
    ]),
  );
  expect(await readCompanies(file)).toEqual([{ name: "Acme again", domain: "acme.example" }]);
  await writeFile(file, JSON.stringify([{ name: "Bad", domain: "localhost" }]));
  await expect(readCompanies(file)).rejects.toThrow("example.com");
});
