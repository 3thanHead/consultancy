import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, expect, test } from "vitest";
import { Budget, DailyLimitError } from "./budget.ts";

let dir: string;
let clock: number;
beforeEach(async () => {
  dir = await mkdtemp(join(tmpdir(), "budget-"));
  clock = Date.parse("2026-12-12T20:00:00Z");
});
afterEach(() => rm(dir, { recursive: true }));

const budget = (perMinute: number, perDay: number, waits: number[] = []) =>
  new Budget({
    dir,
    perMinute,
    perDay,
    now: () => clock,
    wait: async (ms) => {
      waits.push(ms);
      clock += ms;
    },
  });

test("waits when the minute's requests are used", async () => {
  const waits: number[] = [];
  const b = budget(2, 10, waits);
  await b.take();
  clock += 10_000;
  await b.take();
  expect(waits).toEqual([]);
  await b.take();
  expect(waits).toEqual([50_000]);
});

test("the day's limit survives a restart and ends at midnight Pacific", async () => {
  await budget(100, 2).take();
  await budget(100, 2).take();
  await expect(budget(100, 2).take()).rejects.toThrow(DailyLimitError);

  clock = Date.parse("2026-12-13T07:59:00Z"); // still 12 December in California
  await expect(budget(100, 2).take()).rejects.toThrow(DailyLimitError);
  clock = Date.parse("2026-12-13T08:01:00Z");
  await budget(100, 2).take();
});

test("runs at the same time share the day's limit", async () => {
  const tries = Array.from({ length: 10 }, () => budget(100, 4).take());
  const done = await Promise.allSettled(tries);
  expect(done.filter((d) => d.status === "fulfilled")).toHaveLength(4);
});
