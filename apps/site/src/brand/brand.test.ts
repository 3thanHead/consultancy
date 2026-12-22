import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { logo } from "./assets";

// Vitest runs from apps/site (its config), so paths start there.
const root = (path: string) => resolve(process.cwd(), path);
const repo = (path: string) => root(`../../${path}`);

const MASTER = readFileSync(repo("docs/brand/link-and-signal-shallow-v.svg"), "utf8");

// The parts of the symbol every brand file must share with the master: the two
// chain links, the dot, and the signal arc with its stroke.
type Symbol = {
  links: string[];
  dot: { cx: string; cy: string; r: string };
  arc: { d: string; strokeWidth: string; linecap: string };
};

const norm = (d: string | null) => (d ?? "").replace(/\s+/g, " ").trim();

function readSymbol(svg: string): Symbol {
  const doc = new DOMParser().parseFromString(svg, "image/svg+xml");
  const circle = doc.querySelector("circle");
  const group = circle?.parentElement;
  if (!circle || !group) throw new Error("no signal dot");
  const paths = [...group.querySelectorAll(":scope > path")];
  const arc = paths.find((p) => p.getAttribute("fill") === "none");
  if (!arc) throw new Error("no signal arc");
  return {
    links: paths.filter((p) => p !== arc).map((p) => norm(p.getAttribute("d"))),
    dot: {
      cx: circle.getAttribute("cx") ?? "",
      cy: circle.getAttribute("cy") ?? "",
      r: circle.getAttribute("r") ?? "",
    },
    arc: {
      d: norm(arc.getAttribute("d")),
      strokeWidth: arc.getAttribute("stroke-width") ?? "",
      linecap: arc.getAttribute("stroke-linecap") ?? "",
    },
  };
}

// Lists how a file's symbol differs from the master's; empty when it matches.
function symbolErrors(svg: string): string[] {
  const want = readSymbol(MASTER);
  let got: Symbol;
  try {
    got = readSymbol(svg);
  } catch (e) {
    return [(e as Error).message];
  }
  const errors: string[] = [];
  if (JSON.stringify(got.links) !== JSON.stringify(want.links)) errors.push("chain link paths");
  if (JSON.stringify(got.dot) !== JSON.stringify(want.dot)) errors.push("signal dot");
  if (got.arc.d !== want.arc.d) errors.push("signal arc path");
  if (got.arc.strokeWidth !== want.arc.strokeWidth) errors.push("signal arc stroke width");
  if (got.arc.linecap !== want.arc.linecap) errors.push("signal arc linecap");
  return errors;
}

const served = Object.values(logo).map((url) => url.replace(/^\//, ""));

test.each(served)("%s has the master symbol's geometry", (file) => {
  expect(symbolErrors(readFileSync(root(`public/${file}`), "utf8"))).toEqual([]);
});

test.each(served)("%s is an unchanged copy of the brand handoff", (file) => {
  const name = file.replace(/^brand\//, "");
  const source = name.startsWith("link-and-signal-") ? `logo-lockups/${name}` : name;
  expect(readFileSync(root(`public/${file}`), "utf8")).toBe(
    readFileSync(repo(`docs/brand/${source}`), "utf8"),
  );
});

test("every SVG in public/brand is one the site uses", () => {
  const files = readdirSync(root("public/brand")).map((f) => `brand/${f}`);
  expect(files.sort()).toEqual([...served].sort());
});

test("a changed symbol fails the geometry check", () => {
  const lockup = readFileSync(root("public/brand/link-and-signal-horizontal-navy.svg"), "utf8");
  expect(symbolErrors(lockup.replace('r="16"', 'r="12"'))).toEqual(["signal dot"]);
  expect(symbolErrors(lockup.replace('stroke-width="34"', 'stroke-width="30"'))).toEqual([
    "signal arc stroke width",
  ]);
  expect(symbolErrors(lockup.replace('stroke-linecap="round"', 'stroke-linecap="butt"'))).toEqual([
    "signal arc linecap",
  ]);
  expect(symbolErrors(lockup.replace("M 378 472", "M 380 472"))).toEqual(["chain link paths"]);
  expect(symbolErrors(lockup.replace("M 534 206", "M 534 210"))).toEqual(["signal arc path"]);
  expect(symbolErrors("<svg xmlns='http://www.w3.org/2000/svg'></svg>")).toEqual(["no signal dot"]);
});

// The handoff has navy lockups; the white ones are derived from them by their
// colour attribute alone, so the artwork can never drift apart.
test.each(["horizontal", "stacked", "wordmark"])(
  "the white %s logo differs from the navy one only in colour",
  (kind) => {
    const file = (colour: string) =>
      readFileSync(repo(`docs/brand/logo-lockups/link-and-signal-${kind}-${colour}.svg`), "utf8");
    const navy = file("navy");
    expect(navy).toContain(' color="#111827" ');
    expect(file("white")).toBe(navy.replace(' color="#111827" ', ' color="#FFFFFF" '));
  },
);
