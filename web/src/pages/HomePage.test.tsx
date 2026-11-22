import { render, screen } from "@testing-library/react";
import { afterEach, vi } from "vitest";
import { HomePage } from "./HomePage";

afterEach(() => vi.restoreAllMocks());

test("shows API online when status endpoint succeeds", async () => {
  vi.spyOn(globalThis, "fetch").mockResolvedValue(
    new Response(JSON.stringify({ status: "ok" }), { status: 200 }),
  );
  render(<HomePage />);
  expect(await screen.findByText(/API status: online/)).toBeInTheDocument();
});

test("shows API offline when status endpoint fails", async () => {
  vi.spyOn(globalThis, "fetch").mockRejectedValue(new Error("network"));
  render(<HomePage />);
  expect(await screen.findByText(/API status: offline/)).toBeInTheDocument();
});
