import { useEffect } from "react";

// Arriving at a page with a #anchor from another page: the browser looks for
// the anchor before React has rendered it, so scroll to it once it's there.
export function useScrollToHash() {
  useEffect(() => {
    const id = decodeURIComponent(window.location.hash.slice(1));
    if (id) document.getElementById(id)?.scrollIntoView();
  }, []);
}
