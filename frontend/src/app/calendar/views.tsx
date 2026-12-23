"use client";
// The activities of a calendar as a list, a month and bars over the year.
import { useState } from "react";
import Link from "@/components/TLink";
import { showDate } from "@lowcode/ui/DateInput";
import { openFile } from "@lowcode/forms/Files";
import { Activity, bar, Group, inSpan, isLate, monthsOf, moveMonth, STATES, todayOf, weeksOf, yearSpan } from "@/lib/activities";
import { t, locale } from "@/lib/i18n";
import { orgNames } from "@lowcode/core/orgs";

export type ViewProps = { items: Activity[]; groups: Group[]; year: number; onOpen: (a: Activity) => void; mayEdit?: boolean };
const COLORS = ["var(--series-1)", "var(--series-2)", "var(--series-3)", "var(--series-4)", "var(--series-5)"];
const color = (gs: Group[], k?: string) => COLORS[Math.max(0, gs.findIndex((g) => g.key === k)) % COLORS.length];
const when = (a: Activity) => (a.from === a.to ? showDate(a.from) : `${showDate(a.from)} – ${showDate(a.to)}`);
const word = (m: string, how: "long" | "short", year?: boolean) => new Date(m + "-01T00:00:00Z").toLocaleDateString(locale(), { month: how, ...(year ? { year: "numeric" } : {}), timeZone: "UTC" });

export function State({ a }: { a: Activity }) {
  const late = isLate(a, todayOf());
  return <span className={"tag" + (late ? " ac-late" : " kp-t")}>{t(late ? "Past its date" : STATES.find((s) => s.value === (a.status ?? ""))!.label)}</span>;
}

/** The activities under the name of their group; those of none come last. */
function grouped(items: Activity[], groups: Group[]): { name: string; items: Activity[] }[] {
  const out = groups.map((g) => ({ name: g.name, items: items.filter((a) => a.group === g.key) }));
  const rest = items.filter((a) => !groups.some((g) => g.key === a.group));
  return [...out, { name: groups.length ? t("Other activities") : "", items: rest }].filter((g) => g.items.length);
}

export function ListView({ items, groups, onOpen, mayEdit }: ViewProps) {
  return <div className="tbl-wrap"><table className="tbl"><thead><tr><th>{t("Activity")}</th><th>{t("When")}</th><th>{t("Responsible")}</th><th>{t("Status")}</th></tr></thead>
    {grouped(items, groups).map((g, i) => <tbody key={i}>{g.name && <tr className="ac-g"><th colSpan={4} scope="rowgroup">{g.name}</th></tr>}
      {g.items.map((a) => <tr key={a.id}><td>{mayEdit ? <button type="button" className="link dc-n" onClick={() => onOpen(a)}>{a.title}</button> : <b>{a.title}</b>}
        {a.note && <div className="small muted ac-note">{a.note}</div>}
        {!!a.files?.length && <div className="small">{a.files.map((f) => <button key={f.id} type="button" className="link" onClick={() => void openFile(f, undefined, false).catch(() => {})}>{f.name}</button>)}</div>}
        {a.process && <div className="small"><Link href={`/cases/new?type=${encodeURIComponent(a.process)}`}>{t("Open a new case")}</Link></div>}</td>
        <td className="nw">{when(a)}</td><td>{a.org ? orgNames[a.org] ?? a.org : ""}</td><td><State a={a} /></td></tr>)}</tbody>)}
  </table></div>;
}

export function MonthView({ items, groups, year, onOpen }: ViewProps) {
  const span = yearSpan(year), today = todayOf();
  const [month, setMonth] = useState(today >= span.from && today <= span.to ? today.slice(0, 7) : span.from.slice(0, 7));
  const weeks = weeksOf(month);
  return <section aria-label={word(month, "long", true)}>
    <div className="ac-mh"><button type="button" className="btn-s" aria-label={t("Month before")} onClick={() => setMonth(moveMonth(month, -1))}>‹</button><h3 aria-live="polite">{word(month, "long", true)}</h3>
      <button type="button" className="btn-s" aria-label={t("Next month")} onClick={() => setMonth(moveMonth(month, 1))}>›</button></div>
    <div className="ac-m"><div className="ac-w ac-wh" aria-hidden>{weeks[0].map((d) => <span key={d}>{new Date(d + "T00:00:00Z").toLocaleDateString(locale(), { weekday: "short", timeZone: "UTC" })}</span>)}</div>
      {weeks.map((w) => <div key={w[0]} className="ac-w">{w.map((d) => { const here = items.filter((a) => inSpan(a, { from: d, to: d })), out = d.slice(0, 7) !== month;
        return <div key={d} className={"ac-d" + (out ? " out" : "") + (d === today ? " now" : "") + (here.length ? "" : " none")}><time dateTime={d}>{Number(d.slice(8))}</time>
          {here.map((a) => <button key={a.id} type="button" style={{ "--ev": color(groups, a.group) } as React.CSSProperties} title={`${a.title} (${when(a)})`} onClick={() => onOpen(a)}>{a.title}</button>)}</div>; })}</div>)}
    </div>
    {!items.some((a) => inSpan(a, { from: month + "-01", to: month + "-31" })) && <p className="small muted">{t("No activities in this month")}</p>}
  </section>;
}

export function GanttView({ items, groups, year, onOpen }: ViewProps) {
  const span = yearSpan(year), today = todayOf(), now = today >= span.from && today <= span.to ? bar({ from: today, to: today }, span).left : undefined;
  return <div className="ac-gs" tabIndex={0} role="region" aria-label={t("Activities over the year")}><div className="ac-gt">
    <div className="ac-gr ac-gh"><span /><div>{monthsOf(year).map((m) => <span key={m}>{word(m, "short")}</span>)}</div></div>
    {grouped(items, groups).map((g, i) => <div key={i}>{g.name && <div className="ac-gn">{g.name}</div>}
      {g.items.map((a) => { const b = bar(a, span); return <div key={a.id} className="ac-gr"><button type="button" className="link" onClick={() => onOpen(a)}>{a.title}</button>
        <div>{now !== undefined && <i className="ac-now" style={{ left: `${now}%` }} />}
          <span className={"ac-b" + (a.status === "done" ? " done" : a.status === "cancelled" ? " off" : "")} style={{ left: `${b.left}%`, width: `max(6px, ${b.width}%)`, background: color(groups, a.group) }} title={`${a.title}: ${when(a)}`} role="img" aria-label={when(a)} /></div></div>; })}</div>)}
  </div></div>;
}
