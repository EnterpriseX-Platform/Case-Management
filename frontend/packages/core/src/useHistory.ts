"use client";
// Undo and redo for a builder: the last 50 states, and whether the present
// one is stored. Typing in one field is one step, not one per letter.
import { useCallback, useState } from "react";

export type History<T> = { past: T[]; now: T; next: T[]; saved: T; group?: string; at: number };
export const LIMIT = 50, TOGETHER = 1500;

export const begin = <T,>(x: T): History<T> => ({ past: [], now: x, next: [], saved: x, at: 0 });
/** Changes of the same group shortly after each other are one step. */
export function change<T>(h: History<T>, x: T, group?: string, at = 0): History<T> {
  if (x === h.now) return h;
  if (group && group === h.group && at - h.at < TOGETHER) return { ...h, now: x, next: [], at };
  return { ...h, past: [...h.past, h.now].slice(-LIMIT), now: x, next: [], group, at };
}
export const undo = <T,>(h: History<T>): History<T> => (h.past.length ? { ...h, past: h.past.slice(0, -1), now: h.past[h.past.length - 1], next: [h.now, ...h.next], group: undefined } : h);
export const redo = <T,>(h: History<T>): History<T> => (h.next.length ? { ...h, past: [...h.past, h.now], now: h.next[0], next: h.next.slice(1), group: undefined } : h);

export function useHistory<T>(first: T) {
  const [h, setH] = useState(() => begin(first));
  return {
    now: h.now, dirty: h.now !== h.saved, canUndo: h.past.length > 0, canRedo: h.next.length > 0,
    set: useCallback((x: T | ((old: T) => T), group?: string) => { const at = Date.now(); setH((o) => change(o, typeof x === "function" ? (x as (old: T) => T)(o.now) : x, group, at)); }, []),
    undo: useCallback(() => setH(undo), []),
    redo: useCallback(() => setH(redo), []),
    /** Starts again from what was read from the server. */
    load: useCallback((x: T) => setH(begin(x)), []),
    /** This state is stored now; what was changed meanwhile is not. */
    stored: useCallback((x: T) => setH((o) => ({ ...o, saved: x, group: undefined })), []),
  };
}
