// Import with mapping: the types of the server, and small sums of the page.
// No imports with "@/": the tests read it as it is.

export type IntakeField = { key: string; label: string; th?: string; type: string; options?: { value: string; label: string }[]; required?: boolean };
export type IntakeTarget = { key: string; name: string; fields: IntakeField[]; keys: string[]; always?: boolean; invites?: boolean; sends?: boolean; years?: number[]; max?: number };
export type IntakeChoice = { key: string; name: string; app?: string; kind: string };
export type IntakeColumn = { field: string; from?: string; do?: string[]; default?: string; words?: Record<string, string> };
export type IntakeJob = { id?: string; name?: string; target: string; columns: IntakeColumn[]; key?: string; mode?: string; year?: number; invite?: boolean; send?: boolean; savedBy?: string; savedAt?: string };
export type IntakeFile = { columns: string[]; sample: string[][]; rows: number; suggest: IntakeColumn[]; key: string };
export type IntakeRow = { line: number; values: Record<string, unknown>; does: string; name?: string; problems?: string[] };
export type IntakeCheck = { rows: number; counts: Record<string, number>; list: IntakeRow[]; unknown?: Record<string, string[]> };
export type IntakeRun = { id: string; target: string; name: string; job?: string; file: string; by: string; at: string; counts: Record<string, number>; refused?: boolean; check?: IntakeCheck };

/** How a cell can be read, by the type of the field. */
export const DOES: Record<string, { value: string; label: string }[]> = {
  text: [{ value: "trim", label: "Without spaces at the ends" }],
  number: [{ value: "trim", label: "Without spaces at the ends" }, { value: "number", label: "Without commas, Thai digits too" }, { value: "buddhist", label: "Buddhist year to common year" }],
  date: [{ value: "trim", label: "Without spaces at the ends" }, { value: "buddhist", label: "Buddhist year to common year" }],
  bool: [{ value: "trim", label: "Without spaces at the ends" }],
  choice: [{ value: "trim", label: "Without spaces at the ends" }, { value: "code", label: "Names as well as codes" }],
  choices: [{ value: "trim", label: "Without spaces at the ends" }, { value: "code", label: "Names as well as codes" }],
};

/** A saved job on a new file: columns the file does not have are open again,
 * and fields added since are there to choose. */
export function fitJob(job: IntakeJob, file: IntakeFile): { job: IntakeJob; gone: string[] } {
  const kept = new Map(job.columns.map((c) => [c.field, c]));
  const gone: string[] = [];
  const columns = file.suggest.map((s) => {
    const c = kept.get(s.field);
    if (!c) return { ...s, from: undefined };
    if (c.from && !file.columns.includes(c.from)) { gone.push(c.from); return { ...c, from: undefined }; }
    return c;
  });
  return { job: { ...job, columns }, gone };
}

/** What the first rows hold in a column, to see that it is the right one. */
export function example(file: IntakeFile, from?: string): string {
  const i = file.columns.indexOf(from ?? "");
  return i < 0 ? "" : [...new Set(file.sample.map((r) => r[i]?.trim()).filter(Boolean))].slice(0, 2).join(" · ");
}
