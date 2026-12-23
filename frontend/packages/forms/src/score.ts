// Scored questions: what the answers give, and what is still missing. The
// server works the same out again (backend/internal/app/formscore.go).
import type { Field, FileRef } from "@lowcode/core/types";
import { roundTo } from "@lowcode/core/numbers";

export type ScoreOption = { value: string; label: string; points: number; /** this answer needs a detail, or a file */ detail?: boolean; file?: boolean };
export type Question = { key: string; label: string; help?: string; options: ScoreOption[]; /** least points of this question */ pass?: number; /** what to do when it is not reached */ advice?: string };
export type Answer = { q: string; question?: string; a: string; answer?: string; points?: number; detail?: string; files?: FileRef[] };
export type Lack = "answer" | "detail" | "file";
type ScoreField = Pick<Field, "questions" | "passTotal">;

const list = (v: unknown): Answer[] => (Array.isArray(v) ? v.filter((x) => x && typeof x === "object") : []);
export const answerOf = (v: unknown, q: Question): Answer | undefined => list(v).find((x) => x.q === q.key && q.options.some((o) => o.value === x.a));
const lacks = (o: ScoreOption, a: Answer): Lack | undefined => (o.detail && !a.detail?.trim() ? "detail" : o.file && !a.files?.length ? "file" : undefined);

export type Result = { rows: Answer[]; score: number; max: number; passed: boolean; /** there is a mark to reach */ marked: boolean; lacking: { q: Question; what: Lack }[] };
export function scoreOf(f: ScoreField, v: unknown): Result {
  const out: Result = { rows: [], score: 0, max: 0, passed: true, marked: f.passTotal !== undefined && f.passTotal !== null, lacking: [] };
  for (const q of f.questions ?? []) {
    out.max += Math.max(0, ...q.options.map((o) => Number(o.points) || 0));
    const a = answerOf(v, q), o = a && q.options.find((x) => x.value === a.a)!;
    let points = 0;
    if (a && o) {
      const what = lacks(o, a);
      points = what ? 0 : Number(o.points) || 0;
      if (what) out.lacking.push({ q, what });
      out.rows.push({ q: q.key, question: q.label, a: a.a, answer: o.label || a.a, ...(a.detail ? { detail: a.detail } : {}), ...(a.files?.length ? { files: a.files } : {}), points });
      out.score += points;
    } else out.lacking.push({ q, what: "answer" });
    if (typeof q.pass === "number") { out.marked = true; if (!a || points < q.pass) out.passed = false; }
  }
  out.score = roundTo(out.score, 6); out.max = roundTo(out.max, 6);
  if (typeof f.passTotal === "number" && out.score < f.passTotal) out.passed = false;
  out.passed = out.passed && out.rows.length > 0;
  return out;
}

/** The answers with their points, the sum and the result, put into the data; the same object when nothing changed. */
export function withScores(fields: Field[], data: Record<string, any>): Record<string, any> {
  let out = data;
  for (const f of fields) {
    if (f.type !== "score" || !Array.isArray(data[f.key])) continue;
    const r = scoreOf(f, data[f.key]), put = (k: string, v: unknown) => { if (JSON.stringify(out[k]) !== JSON.stringify(v)) { if (out === data) out = { ...data }; out[k] = v; } };
    put(f.key, r.rows); put(`${f.key}_score`, r.score); put(`${f.key}_passed`, r.passed);
  }
  return out;
}
/** What keeps these answers from being sent: anything missing when required, and details and files an answer asks for in any case. */
export const scoreGaps = (f: Field, v: unknown) => scoreOf(f, v).lacking.filter((x) => x.what !== "answer" || f.required);

/** The answers as a table to read. */
export const SCORE_COLUMNS: Field[] = [
  { key: "question", label: "Question", type: "text" }, { key: "answer", label: "Answer", type: "text" }, { key: "points", label: "Points", type: "number", total: true },
  { key: "detail", label: "Detail", type: "textarea" }, { key: "files", label: "Files", type: "file" },
];
