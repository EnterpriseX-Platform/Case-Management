"use client";
// The history of a case, day by day, in words. What was only looked at is
// left out until one asks for it; many changes at once are folded.
import { Fragment, useState } from "react";
import Face from "@/components/Person";
import type { Told, Told1 } from "@/lib/story";
import { dayHead, hour } from "@/lib/when";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";

const FEW = 3, PART = 30;
const KIND = { added: "Row added", removed: "Row removed", changed: "Row changed" } as const;
const Pair = ({ x }: { x: Told1 }) => <span>{x.from !== undefined && x.from !== "-" && <><s>{x.from}</s><span className="sr"> {t("changed to")} </span></>}<b>{x.to === "-" ? t("emptied") : x.to}</b></span>;

/** The rows of a table that differ: which one, which cell, what stood there and what stands there now. */
function Rows({ rows }: { rows: NonNullable<Told1["rows"]> }) {
  const [all, setAll] = useState(false), list = all ? rows : rows.slice(0, FEW);
  return <><ul className="story-rows">{list.map((r, i) => <li key={i} className={`st-${r.kind}`}><b>{t(KIND[r.kind])} {r.no}</b>{r.name && ` “${r.name}”`}
    {r.cells.map((c, j) => <div key={j}><span className="muted">{c.label}</span> {c.rows ? <Rows rows={c.rows} /> : r.kind === "removed" ? <s>{c.from}</s> : <Pair x={c} />}</div>)}</li>)}</ul>
    {rows.length > FEW && <button type="button" className="link small" aria-expanded={all} onClick={() => setAll(!all)}>{all ? t("Show less") : `${t("Show all rows that changed")} (${rows.length})`}</button>}</>;
}
const Change = ({ x }: { x: Told1 }) => <li><span>{x.label}</span><div>{x.to !== undefined ? <Pair x={x} /> : !x.rows && <b>{t("changed")}</b>}{x.rows && <Rows rows={x.rows} />}</div></li>;

function Changes({ x }: { x: Told }) {
  const [all, setAll] = useState(false);
  const many = x.changes.length > FEW + 1, list = many && !all ? x.changes.slice(0, FEW) : x.changes;
  if (!x.changes.length && !x.others) return null;
  return <><ul className="cs-ch">{list.map((c, i) => <Change key={i} x={c} />)}
    {x.others > 0 && (all || !many) && <li className="muted">{t("Other data changed")}: {x.others} {t("items")}</li>}</ul>
    {many && <button type="button" className="link small" aria-expanded={all} onClick={() => setAll(!all)}>{all ? t("Show less") : `${t("Show all changes")} (${x.changes.length + x.others})`}</button>}</>;
}

export default function Story({ list, who }: { list: Told[]; who: (u?: string) => string }) {
  const [all, setAll] = useState(false), [n, setN] = useState(PART);
  const minor = list.filter((x) => x.minor).length, shown = all ? list : list.filter((x) => !x.minor), part = shown.slice(0, n);
  return (
    <section className="card cs-story" aria-label={t("History")}>
      <div className="cs-h"><h2>{t("What has happened")}</h2>
        {minor > 0 && <label className="cx-ck"><input type="checkbox" checked={all} onChange={(e) => setAll(e.target.checked)} />{t("Also who looked at files and took work")} ({minor})</label>}</div>
      <ol className="cs-tl">{part.map((x, i) => {
        const day = dayHead(x.at), name = who(x.by), head = i === 0 || dayHead(part[i - 1].at) !== day;
        return <Fragment key={x.at + i}>
          {head && <li className="cs-day"><h3>{day}</h3></li>}
          {x.stage ? <li className="cs-stage"><i aria-hidden /><div><span className="muted">{t("Entered the stage")}</span> <b>{x.text}</b></div><time dateTime={x.at} title={dt(x.at)}>{hour(x.at)}</time></li>
            : <li className={x.tone ? `cs-${x.tone}` : ""}><Face name={name} size={28} icon="gear" />
              <div><p><b>{name || t("The system")}</b> {x.text}</p>
                {x.note && <blockquote>{x.note}</blockquote>}
                {x.erased ? <p className="small muted">{t("The personal values of this entry were destroyed.")}</p> : <Changes x={x} />}</div>
              <time dateTime={x.at} title={dt(x.at)}>{hour(x.at)}</time></li>}
        </Fragment>;
      })}</ol>
      {shown.length > n && <button type="button" className="btn-s" onClick={() => setN(n + PART * 2)}>{t("Show earlier")} ({shown.length - n})</button>}
    </section>
  );
}
