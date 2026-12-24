"use client";
// What a field starts with: a fixed value, or something known about the
// person, their organisation or the case.
import type { Field as F } from "@lowcode/core/types";
import { host } from "@lowcode/core/host";
import { t } from "@lowcode/core/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import DateInput from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import { Input } from "./FormRenderer";

type Source = { value: string; label: string; types: string[] };
type More = { person: { value: string; label: string }[]; org: { value: string; label: string }[] };
const WORDS = ["text", "textarea"], NUMBERS = [...WORDS, "number"];
const FIXED: [string, string, string, string[]][] = [
  ["person.name", "The person", "Name", WORDS], ["person.id", "The person", "The person themselves", ["user"]], ["person.position", "The person", "Position", WORDS], ["person.email", "The person", "E-mail", WORDS], ["person.phone", "The person", "Phone", WORDS],
  ["org.name", "Their organisation", "Name", WORDS], ["org.code", "Their organisation", "Code", [...WORDS, "org"]], ["org.type", "Their organisation", "Type", WORDS],
  ["org.parentName", "The organisation above", "Name", WORDS], ["org.parent", "The organisation above", "Code", [...WORDS, "org"]],
  ["case.number", "The case", "Case number", WORDS], ["case.fiscalYear", "The case", "Budget year", NUMBERS],
];
/** Whether the first value of a field of this type can be set at all. */
export const startsWith = (type: string) => !["file", "table", "display", "multiselect", "consent", "section", "case"].includes(type);

export default function FirstValue({ f, onChange }: { f: F; onChange: (p: Pick<F, "first" | "default">) => void }) {
  const { data } = useLoad(() => Promise.resolve(host().first?.more?.() ?? { person: [], org: [] } as More));
  const of = (who: string, what: string) => `${t(who)}: ${t(what)}`;
  const all: Source[] = [...FIXED.map(([value, who, what, types]) => ({ value, label: of(who, what), types })),
    ...(data?.person ?? []).map((x) => ({ value: `person.attr:${x.value}`, label: `${t("The person")}: ${x.label}`, types: NUMBERS })),
    ...(data?.org ?? []).map((x) => ({ value: `org.attr:${x.value}`, label: `${t("Their organisation")}: ${x.label}`, types: NUMBERS }))];
  const held = f.first?.startsWith("case.data:"); // a value the case holds, by its key
  const fit = [...all.filter((x) => x.types.includes(f.type) || x.value === f.first), { value: "case.data:", label: of("The case", "A value it holds"), types: [] }];
  const today = { value: "=today", label: t("Today") };
  const how = held ? "case.data:" : f.first ? f.first : f.type === "date" && f.default === "today" ? today.value : f.default !== undefined ? "=fixed" : "";
  const options = [{ value: "", label: t("Empty at first") }, ...(f.type === "date" ? [today] : []), { value: "=fixed", label: t("A fixed value") }, ...fit.map(({ value, label }) => ({ value, label }))];
  return <>
    <div className="fb-prop"><span>{t("What it starts with")}</span>
      <Dropdown options={options} value={how} placeholder={t("Empty at first")} onChange={(v) => onChange(!v ? { first: undefined, default: undefined } : v === today.value ? { first: undefined, default: "today" } : v === "=fixed" ? { first: undefined, default: "" } : { first: v, default: undefined })} />
      {f.first && <span className="small muted">{t(f.readOnly ? "The person sees it and cannot change it. The system works it out again when the form is sent." : "The person can change it. To rule that out, turn on Read-only.")}</span>}</div>
    {held && <div className="fb-prop"><span>{t("Key of the value")}</span><input value={f.first!.slice(10)} onChange={(x) => onChange({ first: "case.data:" + x.target.value.trim(), default: undefined })} /></div>}
    {how === "=fixed" && <div className="fb-prop"><span>{t("Fixed value")}</span>
      {["select", "radio", "checkbox", "org", "user"].includes(f.type)
        ? <Input f={{ ...f, type: f.type === "radio" ? "select" : f.type, readOnly: undefined }} v={f.type === "checkbox" ? f.default === "true" : f.default} set={(v) => onChange({ default: v === undefined ? "" : String(v) })} a={{ "aria-label": t("Fixed value") }} />
        : f.type === "date" ? <DateInput value={f.default} label={t("Fixed value")} onChange={(v) => onChange({ default: v })} />
          : <input value={f.default ?? ""} onChange={(x) => onChange({ default: x.target.value })} />}</div>}
  </>;
}
