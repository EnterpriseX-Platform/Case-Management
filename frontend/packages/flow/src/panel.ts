// A group step in a few words: who takes part and how it is decided.
import { t } from "@lowcode/core/i18n";

type Level = { name?: string; role: string; upTo?: number };
type P = { kind?: string; rule?: string; role?: string; field?: string; levels?: Level[] };

/** name: a role as people call it. */
export function panelWords(x?: string | P | null, name: (role: string) => string = (r) => r): string {
  let p: P | undefined;
  try { p = typeof x === "string" ? (x ? JSON.parse(x) : undefined) : x ?? undefined; } catch { return ""; }
  if (!p?.kind) return "";
  if (p.kind === "levels") return (p.levels ?? []).map((l) => l.name || name(l.role)).join(" → ");
  return `${t(p.kind === "score" ? "Points" : "Vote")}: ${(p.role && name(p.role)) || p.field || "?"}`;
}
