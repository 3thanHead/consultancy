import { act, render } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { pages } from "@/content/pages";
import { usePageHead } from "./usePageHead";

function Head() {
  usePageHead();
  return null;
}

test("following a link changes the title, description and canonical address", async () => {
  const router = createMemoryRouter([{ path: "*", element: <Head /> }]);
  render(<RouterProvider router={router} />);
  const services = pages[1]!;
  for (const path of ["/services", "/services/"]) {
    await act(() => router.navigate("/"));
    expect(document.title).toBe(pages[0]!.title);
    await act(() => router.navigate(path));
    expect(document.title).toBe(services.title);
    expect(document.querySelector('meta[name="description"]')).toHaveAttribute(
      "content",
      services.description,
    );
    expect(document.querySelectorAll('link[rel="canonical"]')).toHaveLength(1);
    expect(document.querySelector('link[rel="canonical"]')).toHaveAttribute(
      "href",
      "https://linkandsignal.com/services",
    );
  }
  await act(() => router.navigate("/nowhere"));
  expect(document.title).toBe("Page not found | Link & Signal");
});
