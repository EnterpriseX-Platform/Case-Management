"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import { SESSION_BACK, sessionEnded } from "./api";

/**
 * Loads data; keeps previous data while reloading (no spinners). Only the
 * latest request may set the result, so a slow earlier request (e.g. before
 * filters were read from the URL) never overwrites a newer one.
 */
export function useLoad<T>(fn: () => Promise<T>, deps: unknown[] = []) {
  const [data, setData] = useState<T | undefined>();
  const [error, setError] = useState<string>();
  const seq = useRef(0);
  const missed = useRef(false); // the session ended before the answer came
  const load = useCallback(() => {
    const n = ++seq.current;
    fn()
      .then((d) => { if (n === seq.current) { setData(d); setError(undefined); } })
      .catch((e) => { if (n === seq.current) { missed.current = e?.status === 401 && sessionEnded(); if (!missed.current) setError(String(e.message ?? e)); } });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);
  useEffect(() => { load(); }, [load]);
  useEffect(() => {
    const again = () => { if (missed.current) { missed.current = false; load(); } };
    window.addEventListener(SESSION_BACK, again);
    return () => window.removeEventListener(SESSION_BACK, again);
  }, [load]);
  return { data, error, reload: load, setData };
}
