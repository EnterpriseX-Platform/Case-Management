"use client";
// When a case type takes new cases, in one line.
import { api } from "@/lib/api";
import { RoundState, roundText } from "@/lib/rounds";
import { useLoad } from "@lowcode/core/useLoad";

/** The rounds of every case type that has them, for the signed-in person. */
export const useRounds = () => useLoad(() => api.get<Record<string, RoundState>>("/api/rounds").catch(() => ({} as Record<string, RoundState>))).data;

export default function RoundLine({ s, at, full }: { s?: RoundState; at?: string; full?: boolean }) {
  if (!s) return null;
  const x = roundText(s, Date.now(), at);
  return <span className={"rd rd-" + x.tone}><i aria-hidden />{x.text}{full && !s.open.length && s.message && <span className="rd-m">{s.message}</span>}</span>;
}
