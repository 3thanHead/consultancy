import { tokens, usd } from "./Usage";

test("formats costs down to a fraction of a cent", () => {
  expect(usd(0)).toBe("$0");
  expect(usd(0.00045)).toBe("$0.00045");
  expect(usd(0.0000001234)).toBe("$0.00000012");
  expect(usd(0.123)).toBe("$0.12");
  expect(usd(3.4)).toBe("$3.40");
});

test("formats token counts", () => {
  expect(tokens(1)).toBe("1 token");
  expect(tokens(12345)).toBe("12,345 tokens");
});
