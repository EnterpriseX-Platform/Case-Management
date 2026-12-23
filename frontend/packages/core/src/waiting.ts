"use client";
// What a page still waits for before it can show something the first time.
// What is asked again behind the page does not count: nothing changes there.
import { useSyncExternalStore } from "react";

let n = 0;
const told = new Set<() => void>();
const step = (by: number) => { n += by; told.forEach((f) => f()); };

export function waitFor<T>(p: Promise<T>): Promise<T> {
  step(1);
  return p.finally(() => step(-1));
}
export const waiting = () => n > 0;
export const useWaiting = () => useSyncExternalStore((f) => { told.add(f); return () => { told.delete(f); }; }, waiting, () => false);
