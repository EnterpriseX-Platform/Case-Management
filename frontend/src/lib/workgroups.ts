// The rows of the work list under the headings of its groups.
import type { WorkPage, WorkRow } from "./worklist";

/**
 * The rows under their headings; a group that began on the page before says its
 * name again. They go by the answer and not by what is chosen now: the answer
 * before stays on the screen until the new one is there.
 */
export function groupsOf(p: WorkPage | undefined, name: (by: string, row: WorkRow) => unknown): { id: number; key: string; count: number; rows: WorkRow[] }[] {
  const by = p?.groupBy, rows = p?.rows ?? [];
  if (!by || !p.groups?.length) return [{ id: 0, key: "", count: 0, rows }];
  return [...new Set(rows.map((x) => x.group ?? 0))].map((id) => {
    const of = rows.filter((x) => (x.group ?? 0) === id);
    return { id, key: String(name(by, of[0]) || "—"), count: p.groups![id]?.count ?? of.length, rows: of };
  });
}
