import { useSyncExternalStore } from "react";

const never = () => () => {};

// False in the ready-made HTML, true once React runs the page.
export const useHydrated = () =>
  useSyncExternalStore(
    never,
    () => true,
    () => false,
  );
