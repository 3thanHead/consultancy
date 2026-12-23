import { render, screen, within } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { afterEach, vi } from "vitest";
import { consultation, nav } from "@/content/site";
import { Layout } from "./Layout";

afterEach(() => vi.restoreAllMocks());

const renderLayout = () =>
  render(
    <RouterProvider
      router={createMemoryRouter([{ path: "/", element: <Layout />, children: [] }])}
    />,
  );

test("the header links to each home section, the services page and the main action", () => {
  vi.spyOn(globalThis, "fetch").mockResolvedValue(new Response("{}", { status: 200 }));
  renderLayout();
  const menu = screen.getByRole("navigation", { name: "Main" });
  for (const item of nav) {
    expect(within(menu).getByRole("link", { name: item.label })).toHaveAttribute("href", item.href);
  }
  expect(within(menu).getByRole("link", { name: consultation.label })).toHaveAttribute(
    "href",
    "/consultation",
  );
});

test("shows API online when the status endpoint succeeds", async () => {
  vi.spyOn(globalThis, "fetch").mockResolvedValue(
    new Response(JSON.stringify({ status: "ok" }), { status: 200 }),
  );
  renderLayout();
  expect(await screen.findByText(/API status: online/)).toBeInTheDocument();
});

test("shows API offline when the status endpoint fails", async () => {
  vi.spyOn(globalThis, "fetch").mockRejectedValue(new Error("network"));
  renderLayout();
  expect(await screen.findByText(/API status: offline/)).toBeInTheDocument();
});
