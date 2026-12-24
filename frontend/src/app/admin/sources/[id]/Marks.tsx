"use client";
// Columns no app may read, and columns that say something about a person.
import Dropdown from "@lowcode/ui/Dropdown";
import { Field } from "@/components/ui";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import type { LinkedColumn, Mark, Source } from "@/lib/linked";
import { useLoad } from "@lowcode/core/useLoad";
import { useObjects } from "./useObjects";

const AS = [{ value: "closed", label: "Closed" }, { value: "personal", label: "Personal" }] as const;
export default function Marks({ s, set }: { s: Source; set: (p: Partial<Source>) => void }) {
  const marks = s.marks ?? [], put = (i: number, p: Partial<Mark>) => set({ marks: marks.map((m, j) => (j === i ? { ...m, ...p } : m)) }), objects = useObjects(s);
  return <section className="card"><h2>{t("Closed and personal columns")}</h2>
    {marks.map((m, i) => <div key={i} className="ox-row">
      <Dropdown required allowCustom a={{ "aria-label": t(s.place.kind === "rest" ? "Path" : "Table") }} placeholder={s.place.kind === "rest" ? "Path" : "Table"} options={objects.options} server={objects.server} value={m.object} onChange={(object: string) => put(i, { object })} />
      <Column s={s} m={m} onChange={(at) => put(i, { at })} />
      <div className="fb-seg" role="group" aria-label={t("Kind")}>{AS.map((x) => <button key={x.value} type="button" aria-pressed={m.as === x.value} className={m.as === x.value ? "on" : ""} onClick={() => put(i, { as: x.value })}>{t(x.label)}</button>)}</div>
      <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${m.object} ${m.at.join(".")}`} onClick={() => set({ marks: marks.filter((_, j) => j !== i) })}>×</button>
    </div>)}
    <button type="button" className="link" onClick={() => set({ marks: [...marks, { object: "", at: [], as: "personal" }] })}>+ {t("Column")}</button>
    {(marks.some((m) => m.as === "personal") || s.party) && <Field label={t("Who gives or receives the personal data")}><input value={s.party ?? ""} aria-required onChange={(x) => set({ party: x.target.value })} /></Field>}
  </section>;
}

/** With a database the columns can be read; the way into an answer is written, "data.national_id". */
function Column({ s, m, onChange }: { s: Source; m: Mark; onChange: (at: string[]) => void }) {
  const pg = s.place.kind === "postgres", known = pg && m.object && !m.object.includes("*");
  const { data } = useLoad(async () => (known ? (await api.post<{ columns?: Pick<LinkedColumn, "at" | "label">[] | null }>(`/api/sources/${s.id}/shape`, { object: m.object }).catch(() => ({ columns: [] }))).columns ?? [] : []), [s.id, known, m.object]);
  if (!pg) return <input className="mono" aria-label={t("Column")} placeholder="data.national_id" spellCheck={false} value={m.at.join(".")} onChange={(x) => onChange(x.target.value.trim() ? x.target.value.trim().split(".") : [])} />;
  return <Dropdown required allowCustom a={{ "aria-label": t("Column") }} placeholder="Column" options={(data ?? []).map((c) => ({ value: c.at[0], label: c.at[0] }))} value={m.at[0] ?? ""} onChange={(v: string) => onChange(v ? [v] : [])} />;
}
