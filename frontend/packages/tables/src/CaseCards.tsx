"use client";
// Cases as cards under each other: a tile with one word, the title, where the
// case stands and one amount. On a phone they stay cards.
import { Record } from "@lowcode/ui/Record";
import { t } from "@lowcode/core/i18n";
import { tx } from "@lowcode/core/text";
import { ActLink, columnOf, DotPill, heading, lineOf, valueOf, words } from "./CaseTable";
import { markName, type Answer, type Row } from "./caselist";

export default function CaseCards({ a }: { a: Answer }) {
  let at = -1;
  return (
    <ol className="cl-cards">{a.rows.flatMap((r) => {
      const g = a.groups?.[r.group ?? 0], out: React.ReactNode[] = [];
      if (g && (r.group ?? 0) !== at) {
        at = r.group ?? 0;
        out.push(<li key={"g" + at} className="cl-g"><b>{words(a.groupType, g.label) || t("Not filled in")}</b> ({g.count.toLocaleString()})
          {a.columns.filter((c) => c.total && g.sums?.[c.key] !== undefined).map((c) => <span key={c.key}>{words(c.type, g.sums![c.key], c)}</span>)}</li>);
      }
      out.push(<Card key={r.id} a={a} r={r} />);
      return out;
    })}</ol>
  );
}

function Card({ a, r }: { a: Answer; r: Row }) {
  const c = a.card ?? {}, say = (key?: string, unit = true) => {
    const col = columnOf(a, key), v = key ? valueOf(a, r, key) : undefined;
    return col && v !== undefined && v !== null && v !== "" ? words(col.type, v, { decimals: col.decimals, unit: unit ? col.unit : undefined }) : "";
  };
  const tile = c.tile ? tx(r.tile) || say(c.tile) : "", far = (k: string) => !!columnOf(a, k)?.long, under = lineOf(a, r, c.under?.filter((k) => !far(k))), more = lineOf(a, r, c.under?.filter(far)), figure = say(c.figure, false), day = say(c.date) || words("date", r.day), unit = columnOf(a, c.figure)?.unit;
  const state = c.state === "summary" ? markName(r.state) : say(c.state);
  const name = tx(c.tileLabel) || (c.tile ? heading(columnOf(a, c.tile) ?? { key: "", label: "" }) : "");
  return (
    <li className={"cl-card" + (c.tile ? "" : " cl-bare") + (r.color ? " hl-" + r.color : "")}>
      {c.tile && <div className={"cl-tile" + (tile ? "" : " cl-none")}><span>{name}</span><b>{tile || "-"}</b></div>}
      <div className="cl-what">
        <div className="cl-title"><Record id={r.id}>{say(c.title) || r.title || r.number}</Record></div>
        {under && <div className="cl-line" title={under}>{under}</div>}
        {more && <div className="cl-line" title={more}>{more}</div>}
      </div>
      <div className={"cl-state" + (r.act && a.view.act?.main ? " cl-both" : "")}>{state && <DotPill color={c.state === "summary" ? r.state?.color : r.tones?.[c.state ?? ""]}>{state}</DotPill>}{r.late && <span className="late-t">{t("Overdue")}</span>}<ActLink a={a} r={r} /></div>
      <div className="cl-sum">{figure && <><b>{figure}</b>{unit && <span>{unit}</span>}</>}{day && <span>{day}</span>}</div>
    </li>
  );
}
