"use client";
// Asks when what is wanted changes, after a write to the same table, and when
// the session is back.
import { ask, host, NotConnected } from "@lowcode/core/host";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { onRecords } from "./about.ts";
import { Reader, type Shown } from "./reading.ts";
import type { Read } from "./types";

/** want: undefined asks for nothing. same: what must stay the same for the old answer to stay on the page. */
export function useRead(table: string, op: string, how: "rows" | "row", want: object | undefined, same: string, still?: boolean): Shown & { again: () => void } {
  const [shown, setShown] = useState<Shown>({}), body = want ? JSON.stringify(want) : "", off = still || !body;
  const reader = useMemo(() => new Reader(setShown), []), was = useRef(same);
  const again = useCallback(() => {
    const read = ask<Read>("data:read");
    void reader.read(() => (read ? read(op, how, JSON.parse(body) as object) : Promise.reject(new NotConnected("data:read"))), off);
  }, [reader, op, how, body, off]);
  useEffect(() => {
    if (was.current !== same) { was.current = same; reader.clear(); }
    again();
    return () => reader.stop();
  }, [again, reader, same]);
  useEffect(() => onRecords(table, again), [table, again]);
  useEffect(() => host().back?.(() => { if (reader.now.missed) again(); }), [reader, again]);
  return { ...shown, again };
}
