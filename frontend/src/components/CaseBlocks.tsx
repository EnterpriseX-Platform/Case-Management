"use client";
// Blocks about one case, for its page and for the page of a step: some of its
// answers, the parts of a form, one amount, a small chart, the papers that
// belong to it and what happened last. Each draws only what the server sent.
import Link from "@/components/TLink";
import { api, type Audit, type DataFieldDef, type EventRec, type FileMeta, type Widget } from "@/lib/api";
import { amountOf, filled, partLine, rowsOf, seriesOf, type CaseForm, type CasePart } from "@/lib/casehead";
import { locale, t } from "@/lib/i18n";
import { story, type Teller } from "@/lib/story";
import { dt, fieldValue } from "@lowcode/core/format";
import { useOrgNames } from "@lowcode/core/orgs";
import { usePeople } from "@lowcode/core/people";
import { tx } from "@lowcode/core/text";
import { tone, toned } from "@lowcode/core/tones";
import { useLoad } from "@lowcode/core/useLoad";
import { openFile } from "@lowcode/forms/Files";
import { RoTable } from "@lowcode/forms/ReadOnlyForm";
import Icon from "@lowcode/ui/Icon";
import { shown } from "@lowcode/ui/Tone";
import { pick } from "./PortalWidgets";

type B = { w: Widget; fields: DataFieldDef[]; vars: Record<string, unknown>; caseId?: string };
/** Opens a part of a form where the data of the case is; null: this reader has no such place. */
export type ToPart = ((part: string, step?: string) => void) | null;

const Top = ({ w, usual, right }: { w: Widget; usual: string; right?: React.ReactNode }) => <div className="bk-h"><h3>{pick(w, "title") || t(usual)}</h3>{right}</div>;
const None = () => <p className="muted small">{t("There is nothing here now.")}</p>;

/** An answer as it is read: several choices stand as small tags, a table as one. */
export function Answer({ f, v }: { f: DataFieldDef; v: unknown }) {
  if (f.columns?.length && Array.isArray(v)) return <RoTable f={f as Parameters<typeof RoTable>[0]["f"]} rows={rowsOf(v)} />;
  if (Array.isArray(v) && v.length && f.options?.length && !toned(v, f)) return <span className="cb-tags">{v.map((x, i) => <span key={i} className="ch-tag">{fieldValue(x, f)}</span>)}</span>;
  return <>{shown(v, f)}</>;
}

export function FieldsBlock({ w, fields, vars }: B) {
  useOrgNames(); usePeople(fields.some((f) => f.type === "user"));
  const of = (k: string) => fields.find((f) => f.key === k);
  const rows = (w.fields ?? []).map((x) => (typeof x === "string" ? { key: x } : x) as { key: string; under?: string[] }).filter((x) => of(x.key));
  return <div><Top w={w} usual="Details" />{rows.length ? <dl className={w.look === "blocks" ? "cb-f cb-blocks" : "cb-f cb-lines"}>{rows.map((x) => { const f = of(x.key)!, wide = !!f.columns?.length;
    return <div key={x.key} className={wide ? "wide" : undefined}><dt>{f.label}</dt><dd><Answer f={f} v={vars[x.key]} />
      {(x.under ?? []).filter((k) => of(k) && filled(vars[k])).map((k) => <span key={k} className="cb-u">{fieldValue(vars[k], of(k))}</span>)}</dd></div>; })}</dl> : <None />}</div>;
}

export const useParts = (caseId?: string, step?: string) => useLoad(() => (caseId ? api.get<CaseForm>(`/api/cases/${caseId}/parts${step ? `?step=${encodeURIComponent(step)}` : ""}`) : Promise.resolve(undefined)), [caseId, step]);

export function PartsBlock({ w, fields, vars, caseId, toPart }: B & { toPart?: ToPart }) {
  const { data, error } = useParts(caseId, w.step), parts = data?.parts ?? [], done = parts.filter((p) => p.done).length;
  const line = (p: CasePart) => partLine(p, (k) => { const f = fields.find((x) => x.key === k); return f ? fieldValue({ ...vars, ...data?.draft }[k], f) : ""; });
  return <div><Top w={w} usual="What was filled in" right={parts.length > 0 && <span className="small muted">{t("Complete")} {done}/{parts.length}</span>} />
    {error ? <p className="muted small">{error}</p> : !parts.length ? (data || !caseId) && <None /> : <ul className="cb-parts">{parts.map((p) => {
      const inside = <><span><b>{p.title}</b><span className="small muted">{p.done ? line(p) : `${t("Still missing")}: ${p.missing!.slice(0, 3).join(", ")}${p.missing!.length > 3 ? ` ${t("and")} ${p.missing!.length - 3} ${t("more")}` : ""}`}</span></span>
        <i className={p.done ? "ok-i" : "no-i"} role="img" aria-label={t(p.done ? "Complete" : "Not complete")}>{p.done && <Icon name="tick" size={14} />}</i></>;
      return <li key={p.key}>{toPart ? <button type="button" onClick={() => toPart(p.key, w.step)}>{inside}</button> : toPart === null || !caseId ? <div>{inside}</div>
        : <Link href={`/cases/${caseId}?tab=data&part=${encodeURIComponent(p.key)}${w.step ? `&step=${encodeURIComponent(w.step)}` : ""}`}>{inside}</Link>}</li>; })}</ul>}</div>;
}

type Paper = { id?: string; name: string };
const papers = (v: unknown): Paper[] => (Array.isArray(v) ? v : filled(v) ? [v] : []).map((x) => (typeof x === "string" ? { name: x } : (x as Paper))).filter((x) => x?.name);

/** The papers a case should have, one line for each question that asks for one. */
export function PapersBlock({ w, fields, vars, caseId }: B) {
  // who attached a file is known where the files are kept
  const { data } = useLoad(() => (caseId ? api.get<{ files: FileMeta[] | null; people: Record<string, string> | null }>(`/api/cases/${caseId}/files`).catch(() => undefined) : Promise.resolve(undefined)), [caseId]);
  const by = (id?: string) => { const f = data?.files?.find((x) => x.id === id); return f && data?.people?.[f.uploadedBy]; };
  const rows = (w.fields ?? []).map((x) => (typeof x === "string" ? x : x.key)).flatMap((k) => fields.find((f) => f.key === k) ?? []);
  return <div><Top w={w} usual="Attachments" />{rows.length ? <ul className="cb-papers">{rows.map((f) => { const xs = papers(vars[f.key]); return (
    <li key={f.key}><i className={xs.length ? "ok-i" : "no-i"} role="img" aria-label={t(xs.length ? "Attached" : "Not attached yet")}>{xs.length > 0 && <Icon name="tick" size={14} />}</i>
      <div><b>{f.label}</b>{xs.length ? xs.map((x, i) => <span key={(x.id ?? "") + i}>{x.id ? <button type="button" className="link" onClick={() => openFile({ id: x.id!, name: x.name }, caseId).catch(() => {})}>{x.name}</button> : x.name}{by(x.id) && <small>{t("Attached by")} {by(x.id)}</small>}</span>) : <small>{t("Not attached yet")}</small>}</div></li>); })}</ul> : <None />}</div>;
}

/** The last things that happened, newest first. */
export function LastBlock({ w, audit, events, tell, who }: { w: Widget; audit: Audit[]; events: EventRec[]; tell: Teller; who: (u: string) => string }) {
  const list = story(audit, events, tell).filter((x) => !x.minor && !x.stage).slice(0, w.count);
  return <div><Top w={w} usual="History" />{list.length ? <ol className="cb-last">{list.map((x, i) => <li key={x.at + i} className={x.tone ? `is-${x.tone}` : undefined}><b>{x.text}</b><small>{[dt(x.at), who(x.by)].filter(Boolean).join(" · ")}</small></li>)}</ol> : <None />}</div>;
}

/** One amount, what it is made of and its largest lines. */
export function AmountBlock({ w, fields, vars }: B) {
  const a = amountOf(w, fields, vars), bare = (f: DataFieldDef | undefined, v: unknown) => fieldValue(v, f && { ...f, unit: undefined });
  if (!a.def && !a.bars.length && !a.top.length) return null; // nothing of it is for this reader
  return <div><Top w={w} usual="Amount" />
    {a.def && <p className="cb-sum"><b>{bare(a.def, a.value)}</b> <span className="muted">{[tx(w.unit) || a.def.unit, a.rows !== undefined && tx(w.rows) && `${a.rows} ${tx(w.rows)}`].filter(Boolean).join(" · ")}</span></p>}
    {a.bars.length > 0 && <dl className="cb-bars">{a.bars.map((b) => <div key={b.key}><dt>{tx(b.label) || b.def.label}{b.rows !== undefined && <span className="muted"> ({b.rows} {t("items")})</span>}</dt><dd>{bare(b.def, b.value)}</dd><span aria-hidden><i style={{ width: `${b.share}%` }} /></span></div>)}</dl>}
    {a.top.length > 0 && <><h4>{t("Largest items")}<span className="muted"> ({a.top.length})</span></h4><dl className="cb-top">{a.top.map((x, i) => <div key={i}><dt>{fieldValue(x.name, x.nameDef)}</dt><dd>{bare(x.def, x.value)}</dd></div>)}</dl></>}
  </div>;
}

/** A few figures side by side, each group with its bars and the same in words. */
export function SeriesBlock({ w, fields, vars }: B) {
  const gs = seriesOf(w, fields, vars), ss = w.series ?? [], color = (i: number) => tone(ss[i].tone || String(i + 1));
  if (!gs.some((g) => g.of.some((x) => x.value !== undefined))) return <div><Top w={w} usual="Chart" /><None /></div>;
  return <div><Top w={w} usual="Chart" right={ss.length > 1 && <span className="cb-key">{ss.map((s, i) => <span key={i} className={color(i)}><i aria-hidden />{tx(s.label)}</span>)}</span>} />
    <ol className="cb-chart" style={{ gridTemplateColumns: `repeat(${gs.length}, minmax(${gs.length > 6 ? "56px" : "0"}, 1fr))` }}>{gs.map((g, n) => <li key={n}>
      <div aria-hidden>{g.of.map((x, i) => <i key={i} className={color(i)} style={{ height: `${x.share}%` }} />)}</div><b>{tx(g.label)}</b>
      {g.of.map((x, i) => <span key={i} className={color(i)}><span className="sr">{tx(ss[i].label)} </span>{x.value === undefined ? "-" : `${x.value.toLocaleString(locale(), { maximumFractionDigits: 4 })}${tx(ss[i].unit) ? (tx(ss[i].unit) === "%" ? "%" : ` ${tx(ss[i].unit)}`) : ""}`}</span>)}</li>)}</ol></div>;
}
