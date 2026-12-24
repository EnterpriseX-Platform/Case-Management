// Which linked tables there are for this person and what they may do there:
// asked once for all blocks of a page.
import { ask, host, NotConnected } from "@lowcode/core/host";
import type { About, AboutAnswer, Op, Table } from "./types";

const FRESH = 5000; // rights can change: a page opened later asks again
let kept: { key: string; at: number; answer: Promise<AboutAnswer> } | undefined;

export function aboutHere(as = "", anew = false): Promise<AboutAnswer> {
  const f = ask<About>("data:about"), key = `${host().space?.() ?? ""}|${as}`;
  if (!f) return Promise.reject(new NotConnected("data:about"));
  if (anew || !kept || kept.key !== key || Date.now() - kept.at > FRESH) {
    const mine = kept = { key, at: Date.now(), answer: f(as || undefined) };
    mine.answer.catch(() => { if (kept === mine) kept = undefined; });
  }
  return kept.answer;
}

/** An operation by its whole name ("loans.list") with its table; undefined when this person may not. */
export function opOf(a: Pick<AboutAnswer, "tables"> | undefined, name?: string): { table: Table; op: Op } | undefined {
  for (const table of a?.tables ?? []) { const op = table.ops.find((o) => o.op === name); if (op) return { table, op }; }
}

/** Blocks of a table ask again after somebody wrote to it on this page. */
const RECORDS = "lc:records";
export const tellRecords = (table: string) => { if (typeof window !== "undefined") window.dispatchEvent(new CustomEvent(RECORDS, { detail: { table } })); };
export function onRecords(table: string, f: () => void): () => void {
  const hear = (e: Event) => { if ((e as CustomEvent<{ table?: string }>).detail?.table === table) f(); };
  window.addEventListener(RECORDS, hear);
  return () => window.removeEventListener(RECORDS, hear);
}
