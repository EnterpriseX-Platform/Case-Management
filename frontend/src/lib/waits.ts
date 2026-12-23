// What a case waits for that nobody has to do, in words.
import type { CaseWait, Repeated } from "./api";
import { t } from "./i18n.ts";

export type Waiting = { text: string; until?: string };
const FOR: Record<CaseWait["kind"], string> = { time: "Waiting for the time that was set", message: "Waiting for an answer from outside", cases: "Waiting for its sub-cases", system: "The system is working on it", stopped: "Stopped: somebody has to look at it" };

/** The soonest first; what has no day after those that have one. */
export function waitWords(waits: CaseWait[], rounds: Repeated[] = [], kids = 0): Waiting[] {
  const next = rounds.filter((r) => !r.over).flatMap((r): Waiting[] => { const n = r.rounds.filter((x) => x.state === "waiting").sort((a, b) => a.opens.localeCompare(b.opens))[0]; return n ? [{ text: `${r.name}: ${t("round")} ${n.no} ${t("of")} ${r.rounds.length}`, until: `${n.opens}T00:00:00` }] : []; });
  const own = new Set(rounds.map((r) => r.node));
  return [...next, ...waits.filter((w) => !own.has(w.node)).map((w) => ({ text: `${w.name ? `${w.name}: ` : ""}${t(FOR[w.kind])}${w.kind === "cases" && kids ? ` (${kids})` : ""}`, until: w.until }))]
    .sort((a, b) => (a.until ?? "9").localeCompare(b.until ?? "9"));
}
