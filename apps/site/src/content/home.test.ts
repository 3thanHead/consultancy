import { home } from "./home";

test("the illustrative mockup uses no real record or company", () => {
  expect(home.mockup.record).toMatch(/^VND-0+$/);
  expect(home.mockup.caption).toMatch(/^Illustrative/);
});
