// Undo and redo of a builder: what it was, what it is, what was taken back.
export type Hist<T> = { past: T[]; now: T; next: T[]; at: number };

export const begin = <T,>(now: T): Hist<T> => ({ past: [], now, next: [], at: 0 });

/** A change. Quick typing in one place counts as one step; `whole` is always one of its own. */
export function step<T>(h: Hist<T>, now: T, at: number, whole = false, was = h.now): Hist<T> {
  const apart = whole || at - h.at > 800 || !h.past.length;
  return { past: apart ? [...h.past.slice(-49), was] : h.past, now, next: [], at: whole ? 0 : at };
}
/** The server took `sent` and has it as `x` now: what was changed meanwhile stays. */
export const taken = <T,>(h: Hist<T>, x: T, sent: T): Hist<T> => (h.now === sent ? { ...h, now: x, at: 0 } : h);
export const undo = <T,>(h: Hist<T>): Hist<T> => (h.past.length ? { past: h.past.slice(0, -1), now: h.past[h.past.length - 1], next: [...h.next, h.now], at: 0 } : h);
export const redo = <T,>(h: Hist<T>): Hist<T> => (h.next.length ? { past: [...h.past, h.now], now: h.next[h.next.length - 1], next: h.next.slice(0, -1), at: 0 } : h);
