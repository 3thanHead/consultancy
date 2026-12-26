import { routes } from "@/routes";
import { pages } from "./pages";

test("every public route is in the page list, so it gets HTML and a place in the sitemap", () => {
  const children = routes[0]?.children ?? [];
  const paths = children
    .filter((route) => route.path !== "*")
    .map((route) => (route.index ? "/" : `/${route.path}`));
  expect(routes).toHaveLength(1);
  expect(pages.map((page) => page.path)).toEqual(paths);
});

test("every page has its own title and description", () => {
  expect(new Set(pages.map((page) => page.title)).size).toBe(pages.length);
  expect(new Set(pages.map((page) => page.description)).size).toBe(pages.length);
  for (const page of pages) expect(page.description).not.toBe("");
});
