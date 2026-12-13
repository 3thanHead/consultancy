// Keeps Gemini requests inside the free tier. Every request is written to a
// file for its day before it's sent, so the count survives restarts and is
// shared by every agent on this machine.
import { randomUUID } from "node:crypto";
import { appendFile, mkdir, readFile } from "node:fs/promises";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

/** The day's requests are used up: stop, and carry on tomorrow. */
export class DailyLimitError extends Error {}

export interface BudgetOptions {
  dir: string;
  perMinute: number;
  perDay: number;
  now?: () => number;
  wait?: (ms: number) => Promise<unknown>;
}

// Google resets the daily count at midnight Pacific. en-CA gives YYYY-MM-DD.
const pacificDay = new Intl.DateTimeFormat("en-CA", { timeZone: "America/Los_Angeles" });

export class Budget {
  readonly #options: Required<BudgetOptions>;

  constructor(options: BudgetOptions) {
    this.#options = { now: Date.now, wait: sleep, ...options };
  }

  /** Counts one request, waiting for the minute's limit. Throws DailyLimitError at the day's. */
  async take(): Promise<void> {
    const { dir, perMinute, perDay, now, wait } = this.#options;
    await mkdir(dir, { recursive: true });
    for (;;) {
      const file = join(dir, `gemini-${pacificDay.format(now())}.log`);
      const entries = await read(file);
      if (entries.length >= perDay) throw this.#dailyLimit();
      const recent = entries.map(([at]) => Number(at)).filter((at) => now() - at < 60_000);
      if (recent.length >= perMinute) {
        await wait(Math.max(60_000 - (now() - Math.min(...recent)), 1));
        continue;
      }
      // Two runs can get here together: the order of the lines decides who
      // has the day's last request.
      const id = randomUUID();
      await appendFile(file, `${now()} ${id}\n`);
      const place = (await read(file)).findIndex((entry) => entry[1] === id);
      if (place < 0 || place >= perDay) throw this.#dailyLimit();
      return;
    }
  }

  #dailyLimit(): DailyLimitError {
    return new DailyLimitError(
      `reached the daily limit of ${this.#options.perDay} Gemini requests (resets at midnight Pacific)`,
    );
  }
}

async function read(file: string): Promise<string[][]> {
  try {
    const text = await readFile(file, "utf8");
    return text
      .split("\n")
      .filter(Boolean)
      .map((line) => line.split(" "));
  } catch (err) {
    if ((err as NodeJS.ErrnoException).code === "ENOENT") return [];
    throw err;
  }
}
