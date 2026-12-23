"use client";
// The list a piece of work was opened from, in its order: the work page steps
// through it, and finishing one opens the next.
const KEY = "cm.queue";
export function readQueue(): string[] | null {
  try { const x = JSON.parse(sessionStorage.getItem(KEY) ?? "null"); return Array.isArray(x) && x.length ? x : null; } catch { return null; }
}
export function writeQueue(ids: string[]) {
  try { sessionStorage.setItem(KEY, JSON.stringify(ids.slice(0, 200))); } catch { /* storage blocked */ }
}
