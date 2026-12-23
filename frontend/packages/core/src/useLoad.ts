"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import { host } from "./host";
import { waitFor } from "./waiting";

/**
 * Loads data; keeps previous data while reloading (no spinners). Only the
 * latest request may set the result, so a slow earlier request (e.g. before
 * filters were read from the URL) never overwrites a newer one.
 */
export function useLoad<T>(fn: () => Promise<T>, deps: unknown[] = []) {
  const [data, setData] = useState<T | undefined>();
  const [error, setError] = useState<string>();
  const seq = useRef(0);
  const got = useRef(false); // something is on the screen already
  const missed = useRef(false); // the session ended before the answer came
  const load = useCallback(() => {
    const n = ++seq.current;
    (got.current ? fn() : waitFor(fn()))
      .then((d) => { if (n === seq.current) { got.current = true; setData(d); setError(undefined); } })
      .catch((e) => { if (n === seq.current) { missed.current = !!host().signedOut?.(e); if (!missed.current) setError(String(e.message ?? e)); } });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);
  useEffect(() => { load(); }, [load]);
  useEffect(() => {
    const again = () => { if (missed.current) { missed.current = false; load(); } };
    return host().back?.(again);
  }, [load]);
  return { data, error, reload: load, setData };
}
