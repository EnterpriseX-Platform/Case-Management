// Documents of all cases: how they are arranged in folders, and what the
// server answers (backend internal/app/documents.go).
export type DocView = { types?: string[]; /** a folder for each value of the first, in it one for each of the second … */ by?: string[] };
export type DocType = { key: string; name: string; fields: { key: string; label?: string; type: string }[]; files: { key: string; label?: string }[] };
export type DocFile = { id: string; name: string; size: number; class?: string; no?: number; wait?: boolean; at: string; by: string; caseId: string; number: string; title: string; type: string };
export type DocList = { names: string[]; level: string; folders: { key: string; name: string; files: number; size: number; last: string }[]; files: DocFile[]; total: number; size: number; more?: boolean; oldest?: string };
export type Missing = { rows: { id: string; number: string; title: string; stage: string; status: string; by: string; at: string }[]; total: number; of: number; oldest?: string };

export const FOLDERS = 3;
export const USUAL: DocView = { by: ["created.fiscalYear", "processKey"] };

type Opt = { value: string; label: string };
/** What folders can be made of: what every case has, and the fields of the chosen case types. A date makes a folder a budget year. */
export function folderFields(types: DocType[], chosen: string[] | undefined, t: (s: string) => string): Opt[] {
  const of = chosen?.length ? types.filter((x) => chosen.includes(x.key)) : types;
  const out: Opt[] = [
    { value: "created.fiscalYear", label: t("Budget year it was opened") }, { value: "fiscalYear", label: t("Budget year of the case") }, { value: "processKey", label: t("Case type") },
    { value: "stage", label: t("Stage") }, { value: "status", label: t("Status") }, { value: "created.month", label: t("Month it was opened") },
  ];
  const seen = new Map<string, Set<string>>();
  of.forEach((x) => x.fields.forEach((f) => { const k = `data.${f.key}${f.type === "date" ? "|fiscalYear" : ""}`; seen.set(k, (seen.get(k) ?? new Set()).add(`${f.label || f.key}${f.type === "date" ? ` (${t("Budget year")})` : ""}`)); }));
  seen.forEach((labels, value) => out.push({ value, label: Array.from(labels).join(" / ") }));
  return out;
}

/** The folders with one of them changed; an empty one takes those inside it away as well only when it is the last. */
export function withFolder(by: string[], i: number, v: string): string[] {
  const out = by.slice();
  if (v) out[i] = v; else out.splice(i, 1);
  return out.filter((x, n) => x && out.indexOf(x) === n).slice(0, FOLDERS);
}
