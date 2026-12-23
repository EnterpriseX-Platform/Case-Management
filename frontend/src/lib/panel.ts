// A group step in a few words: who takes part and how it is decided.
import { t } from "./i18n";

type Level = { name?: string; role: string; upTo?: number };
type P = { kind?: string; rule?: string; role?: string; field?: string; levels?: Level[] };

export function panelWords(x?: string | P | null): string {
  let p: P | undefined;
  try { p = typeof x === "string" ? (x ? JSON.parse(x) : undefined) : x ?? undefined; } catch { return ""; }
  if (!p?.kind) return "";
  if (p.kind === "levels") return (p.levels ?? []).map((l) => l.name || l.role).join(" → ");
  return `${t("Vote")}: ${p.role || p.field || "?"}`;
}
