import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, resolve } from "node:path";

// Vitest runs from apps/site (its config).
const src = resolve(process.cwd(), "src");

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? files(path) : [path];
  });
}

const styled = files(src).filter(
  (f) => /\.(css|tsx?)$/.test(f) && !/\.test\.tsx?$/.test(f) && !f.endsWith("tokens.css"),
);

test("colours come only from the tokens", () => {
  const literal = /#[0-9a-f]{3,8}\b|\brgba?\(|\bhsla?\(/i;
  const offenders = styled.filter((f) => literal.test(readFileSync(f, "utf8")));
  expect(offenders).toEqual([]);
});

test("the old Consultancy name is gone from the site", () => {
  const offenders = styled.filter((f) => /\bConsultancy\b/.test(readFileSync(f, "utf8")));
  expect(offenders).toEqual([]);
});

test("the tokens define every brand colour and font role", () => {
  const tokens = readFileSync(join(src, "tokens.css"), "utf8");
  for (const name of [
    "--color-deep-navy: #111827",
    "--color-cool-white: #f8fafc",
    "--color-signal-orange: #ff6b35",
    "--color-mist: #dde6f1",
    "--surface:",
    "--text:",
    "--action:",
    "--panel:",
    "--divider:",
    '--font-display: "Poppins"',
    "--font-mono: Consolas",
  ]) {
    expect(tokens).toContain(name);
  }
  expect(tokens).toMatch(/--font-body:\s*Corbel/);
});
