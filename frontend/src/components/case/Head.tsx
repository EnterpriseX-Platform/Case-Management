"use client";
// The top of the page of a case as its type names it: state and tags, facts,
// figures and the way of the case in a few named steps.
import Link from "@/components/TLink";
import type { ActionView, Case, DataFieldDef, StageView, Work } from "@/lib/api";
import { spanWords, stepNow, toldBy, type HeadStep, type HeadValue, type HeadView } from "@/lib/casehead";
import { t } from "@/lib/i18n";
import { useRouter } from "@/lib/nav";
import { loopLabel, th } from "@lowcode/core/format";
import { usePeople } from "@lowcode/core/people";
import { tx } from "@lowcode/core/text";
import { stageLabel, tone } from "@lowcode/core/tones";
import { DotPill, heading, words } from "@lowcode/tables/CaseTable";
import Icon from "@lowcode/ui/Icon";
import { shown } from "@lowcode/ui/Tone";

type P = {
  h: HeadView; c: Case; stages: StageView[]; fields: DataFieldDef[]; /** the steps the reader does */ mine: Work[]; actions: ActionView[];
  onAct: (a: ActionView) => void; /** where the case is printed; not there without the right */ print?: string; onReport?: () => void; busy?: boolean; /** buttons of the page when the case type wants none here */ tools?: React.ReactNode; /** what can be done with a closed case */ closed?: React.ReactNode;
};

export default function Head({ h, c, stages, fields, mine, actions, onAct, print, onReport, busy, tools, closed }: P) {
  const r = useRouter(), vars = c.instance.vars;
  usePeople(fields.some((f) => f.type === "user"));
  const def = (x: HeadValue) => (x.data ? fields.find((f) => f.key === x.key) : undefined);
  const name = (x: HeadValue) => (x.data ? def(x)?.label ?? "" : heading({ key: x.key, label: x.label ?? "" }));
  const value = (x: HeadValue) => (x.data ? shown(vars[x.key], def(x)) : words(x.type, x.value) || "-");
  const there = (x: HeadValue) => !x.data || !!def(x);
  const now = toldBy(c.status, stages);
  const cards = (h.cards ?? []).filter((x) => x.of.every(there)), facts = (h.facts ?? []).filter(there), numbered = !c.title || facts.some((x) => x.key === "number" && !x.data);
  const report = h.print && onReport && <button type="button" className="btn-o" disabled={busy} onClick={onReport}><Icon name="load" size={18} />{tx(h.print.label)}</button>;
  return <>
    <section className="card ch" aria-label={t("Facts of the case")}>
      <div className="ch-top">
        <button type="button" className="ch-back" aria-label={t("Back")} title={t("Back")} onClick={() => (history.length > 1 ? history.back() : r.push("/cases"))}><Icon name="back" size={18} /></button>
        <div className="ch-tags"><DotPill color={now?.color}>{now ? stageLabel(now) : th(c.status)}</DotPill>
          {(h.tags ?? []).filter(there).map((x, i) => { const [a, b = ""] = (tx(x.text) || "{}").split("{}"); return <span key={i} className="ch-tag">{a}{(tx(x.text) || "{}").includes("{}") && value(x)}{b}</span>; })}
          {!numbered && <span className="ch-no">{c.number}</span>}</div>
        <div className="actions">
          {h.actions ? <>
            {mine.map((w, i) => <Link key={w.id} className={i ? "btn-o" : "btn"} href={`/work/${w.id}`}>{w.name}{loopLabel(w.input, w.assignee)}</Link>)}
            {actions.filter((a) => a.allowed).map((a) => <button key={a.key} type="button" className="btn-o" onClick={() => onAct(a)}>{a.label}</button>)}
            {closed}
            {print && <Link className="btn-o" href={print}>{t("Print")}</Link>}
          </> : tools}
          {report}
        </div>
      </div>
      <h1>{c.title || c.number}</h1>
      {facts.length > 0 && <dl className="ch-facts">{facts.map((x, i) => <div key={i}><dt>{name(x)}</dt><dd>{value(x)}</dd></div>)}</dl>}
    </section>
    {cards.length > 0 && <dl className="ch-cards">{cards.map((x, i) => (
      <div key={i} className={`card ${tone(x.tone)}`}>
        <dt>{x.icon && <span aria-hidden><Icon name={x.icon} size={16} /></span>}{tx(x.label) || name(x.of[0])}</dt>
        <dd>{x.kind === "span" ? spanWords(...(x.of.map((y) => (y.data ? vars[y.key] : y.value)) as [unknown, unknown])) : x.kind === "days" ? <>{value(x.of[0])} <span aria-hidden>→</span><span className="sr">{t("until")}</span> {value(x.of[1])}</> : value(x.of[0])}</dd>
      </div>))}</dl>}
    {!!h.strip?.length && <Strip list={h.strip} />}
  </>;
}

const STATE = { done: "Done", now: "Now", later: "Not yet" } as const;

/** The way of the case. On a phone one line says where it is. */
function Strip({ list }: { list: HeadStep[] }) {
  const n = stepNow(list);
  return <section className="card ch-way" aria-label={t("Steps of the case")}>
    <ol>{list.map((x, i) => <li key={i} className={`is-${x.state}`} aria-current={x.state === "now" ? "step" : undefined}>
      <i aria-hidden>{x.state === "done" && <Icon name="tick" size={14} />}</i><span>{tx(x.label)}<span className="sr"> {t(STATE[x.state])}</span></span></li>)}</ol>
    {n > 0 && <p aria-hidden><b>{n}/{list.length}</b> {tx(list[n - 1].label)}</p>}
  </section>;
}
