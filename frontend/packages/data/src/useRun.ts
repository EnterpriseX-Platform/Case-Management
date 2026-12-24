"use client";
// Writing from a page. ended is called before the other blocks of the table
// hear of it, so that the page can go on to where the record stands now.
import { useEffect, useMemo, useRef, useState } from "react";
import { tellRecords } from "./about.ts";
import { Writer, type Writing } from "./writing.ts";

export function useRun(table: string, ended?: (w: Writing) => void, start?: Partial<Writing>): Writer {
  const [, draw] = useState(0), end = useRef(ended);
  end.current = ended;
  const [first] = useState(start);
  const w = useMemo(() => new Writer(() => draw((n) => n + 1), (x) => { end.current?.(x); tellRecords(table); }, first), [table, first]);
  useEffect(() => () => w.stop(), [w]);
  return w;
}

/** Whether something has been going on for a while. */
export function useLate(on: boolean, ms = 3000): boolean {
  const [late, setLate] = useState(false);
  useEffect(() => { if (!on) return setLate(false); const id = setTimeout(() => setLate(true), ms); return () => clearTimeout(id); }, [on, ms]);
  return late;
}
