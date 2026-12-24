"use client";
// Which rows somebody sees. Without a rule nobody sees any.
import Dropdown from "@lowcode/ui/Dropdown";
import { RuleList, type Rule } from "@lowcode/ui/RuleList";
import { t } from "@/lib/i18n";
import { fromRules, rowRule, rowsOf, ruleFields, toRules, type Linked, type RowRule, type RowsOf, type RowTest } from "@/lib/linked";
import { tx } from "@lowcode/core/text";
import { ColumnPick, RolePick, useHeld, type TableProps } from "./parts";

export const ROWS: { value: RowsOf; label: string }[] = [
  { value: "all", label: "Every row" }, { value: "unit", label: "Only of the person's own unit" }, { value: "below", label: "Own unit and those below" }, { value: "own", label: "Only the person's own" }, { value: "other", label: "Rows that fit conditions" },
];
const EACH = "each";
/** Values that come from who asks. */
export const FROM: { value: string; label: string }[] = [
  { value: "org.code", label: "Unit of the person" }, { value: "org.below", label: "Unit of the person and those below" }, { value: "person.id", label: "The person" }, { value: "person.attr:", label: "An attribute of the person" }, { value: "org.attr:", label: "An attribute of the unit" },
];

/** A rule the server takes: somebody has it, and it says which rows. */
const whole = (r: RowRule) => r.roles.length > 0 && (!!r.all || (!!r.where?.length && r.where.every((x) => x.column && !x.from?.endsWith(":"))));

export default function RowRules({ c, table, set, off }: Pick<TableProps, "c" | "table" | "set" | "off">) {
  const [rules, all, open] = useHeld(table.rows, (x) => x.every(whole), (rows) => set((x) => ({ ...x, rows }))), one = rules.length === 1 && rules[0].roles.join() === "*", simple = one || !rules.length;
  const put = (i: number, r: RowRule) => all(rules.map((y, j) => (j === i ? r : y)));
  const choose = (v: string) => {
    if (v !== EACH) return all([rowRule(["*"], v as RowsOf, guess(table, v as RowsOf))]);
    const old = rules[0] ?? { roles: [], all: true };
    all((c.roles ?? []).length ? c.roles!.map((r) => ({ ...old, roles: [r.key] })) : [{ ...old, roles: [] }]);
  };
  return <section className="card"><div className="ox-h"><h3>{t("Which rows")}</h3>{open && <span className="small" role="status">{t("Not stored yet")}</span>}</div>
    <div className="ox-line"><Dropdown required disabled={off} placeholder="Choose" a={{ "aria-label": t("Which rows") }} options={[...ROWS.map((x) => ({ value: x.value as string, label: t(x.label) })), { value: EACH, label: t("Different for each role") }]} value={simple ? (rules.length ? rowsOf(rules[0]).kind : "") : EACH} onChange={choose} /></div>
    {simple ? rules[0] && <One table={table} r={rules[0]} off={off} put={(r) => put(0, r)} /> : <>
      {rules.map((r, i) => <div key={i} className="ox-rule"><div className="ox-line"><RolePick c={c} off={off} label={t("Who")} value={r.roles} onChange={(roles) => put(i, { ...r, roles })} />
        <Dropdown required disabled={off} a={{ "aria-label": t("Which rows") }} options={ROWS.map((x) => ({ value: x.value, label: t(x.label) }))} value={rowsOf(r).kind} onChange={(v: RowsOf) => put(i, rowRule(r.roles, v, guess(table, v)))} />
        {!off && <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${t("Which rows")} ${i + 1}`} onClick={() => all(rules.filter((_, j) => j !== i))}>×</button>}</div>
        <One table={table} r={r} off={off} put={(x) => put(i, x)} /></div>)}
      {!off && <button type="button" className="link" onClick={() => all([...rules, { roles: [], all: true }])}>+ {t("Role")}</button>}</>}
  </section>;
}

/** A column that sounds like it: only a beginning, it stands there to be changed. */
function guess(table: Linked, kind: RowsOf): string | undefined {
  const word = kind === "own" ? /(owner|created_by|person|user|officer)/ : /(org|unit|agency|office|dep)/;
  return kind === "all" || kind === "other" ? undefined : (table.columns.find((c) => word.test(c.at.join("_").toLowerCase())) ?? table.columns[0])?.key;
}

function One({ table, r, off, put }: { table: Linked; r: RowRule; off: boolean; put: (r: RowRule) => void }) {
  const { kind, column, more } = rowsOf(r), cols = table.columns, fields = ruleFields(cols, tx), asks = more.filter((x) => x.from && x.from !== "today"), fixed = more.filter((x) => !x.from || x.from === "today");
  if (kind === "all") return null;
  const store = (col: string | undefined, a: RowTest[], f: RowTest[]) => put(rowRule(r.roles, kind, col, [...a, ...f]));
  const ask = (i: number, p: Partial<RowTest>) => store(column, asks.map((x, j) => (j === i ? { ...x, ...p } : x)), fixed);
  return <div className="ox-under">
    {kind !== "other" && <div className="ox-line"><span className="small">{t(kind === "own" ? "The person stands in" : "The unit stands in")}</span><ColumnPick label={t(kind === "own" ? "The person stands in" : "The unit stands in")} off={off} cols={cols} value={column} onChange={(v) => { if (v) store(v, asks, fixed); }} /></div>}
    {asks.map((x, i) => { const from = FROM.find((y) => (y.value.endsWith(":") ? x.from!.startsWith(y.value) : y.value === x.from)); return <div key={i} className="ox-line">
      <ColumnPick label={t("Column")} off={off} cols={cols} value={x.column} onChange={(v) => { if (v) ask(i, { column: v }); }} /><span aria-hidden>=</span>
      <Dropdown required disabled={off} a={{ "aria-label": t("Value") }} options={FROM.map((y) => ({ value: y.value, label: t(y.label) }))} value={from?.value ?? ""} onChange={(v: string) => ask(i, { from: v, op: v === "org.below" ? "in" : "eq" })} />
      {from?.value.endsWith(":") && <input className="mono" disabled={off} aria-label={t("Attribute")} placeholder={t("Attribute")} value={x.from!.slice(from.value.length)} onChange={(y) => ask(i, { from: from.value + y.target.value.trim() })} />}
      {!off && <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${t("Column")} ${x.column}`} onClick={() => store(column, asks.filter((_, j) => j !== i), fixed)}>×</button>}</div>; })}
    <fieldset disabled={off} className="ox-bare"><RuleList rules={toRules(fixed)} fields={fields} onChange={(x?: Rule[]) => store(column, asks, fromRules(x, cols))} />
      {!off && <button type="button" className="link small" onClick={() => store(column, [...asks, { column: cols[0]?.key ?? "", op: "eq", from: "person.attr:" }], fixed)}>+ {t("Condition on who asks")}</button>}</fieldset>
  </div>;
}

/** A rule in words, for whoever reads it. */
export function rowWords(r: RowRule, table: Linked, words: (rules: Rule[]) => string[]): string {
  const { kind, column, more } = rowsOf(r), name = (k?: string) => tx(table.columns.find((c) => c.key === k)?.label) || k || "";
  const asks = more.filter((x) => x.from && x.from !== "today").map((x) => { const f = FROM.find((y) => (y.value.endsWith(":") ? x.from!.startsWith(y.value) : y.value === x.from)); return `${name(x.column)} ${x.op === "in" || x.op === "eq" ? "=" : x.op} ${f ? t(f.label) : x.from}${f?.value.endsWith(":") ? ` “${x.from!.slice(f.value.length)}”` : ""}`; });
  return [...(kind === "other" ? [] : [t(ROWS.find((x) => x.value === kind)!.label) + (column ? ` (${name(column)})` : "")]), ...asks, ...words(toRules(more))].join(", ");
}
