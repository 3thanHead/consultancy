import { useEffect } from "react";
import { useLocation } from "react-router";
import { notFoundTitle, pages } from "@/content/pages";
import { pageURL } from "@/seo";

// Finds a head tag, or adds it (the dev server's pages have none).
function headTag(tag: "meta" | "link", key: string, value: string) {
  let element = document.head.querySelector(`${tag}[${key}="${value}"]`);
  if (!element) {
    element = document.createElement(tag);
    element.setAttribute(key, value);
    document.head.append(element);
  }
  return element;
}

// Keeps the title, description and canonical address right when a link opens
// another page without loading its HTML.
export function usePageHead() {
  const { pathname } = useLocation();
  useEffect(() => {
    const path = pathname.replace(/(.)\/+$/, "$1");
    const page = pages.find((p) => p.path === path);
    document.title = page?.title ?? notFoundTitle;
    if (!page) return;
    headTag("meta", "name", "description").setAttribute("content", page.description);
    headTag("link", "rel", "canonical").setAttribute("href", pageURL(page.path));
  }, [pathname]);
}
