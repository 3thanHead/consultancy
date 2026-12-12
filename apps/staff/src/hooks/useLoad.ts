import { useCallback, useEffect, useState } from "react";

interface Loaded<T> {
  load: () => Promise<T>;
  data?: T;
  error?: unknown;
}

// useLoad calls load when it changes (wrap it in useCallback) and on reload().
// A slower, older answer never replaces a newer one.
export function useLoad<T>(load: () => Promise<T>) {
  const [loaded, setLoaded] = useState<Loaded<T>>();
  const [count, setCount] = useState(0);

  useEffect(() => {
    let current = true;
    load().then(
      (data) => current && setLoaded({ load, data }),
      (error: unknown) => current && setLoaded({ load, error }),
    );
    return () => {
      current = false;
    };
  }, [load, count]);

  const reload = useCallback(() => setCount((n) => n + 1), []);
  const now = loaded?.load === load ? loaded : undefined;
  return { data: now?.data, error: now?.error, reload };
}
