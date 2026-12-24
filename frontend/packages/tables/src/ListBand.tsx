"use client";
// The band above a list: what all its cases come to, a part of them, and how
// they are spread. The server counted; the reader's search does not change it.
import { tone } from "@lowcode/core/tones";
import { t } from "@lowcode/core/i18n";
import { tx } from "@lowcode/core/text";
import { words } from "./CaseTable";
import { arcs, markName, share, type Band, type Summary } from "./caselist";

export default function ListBand({ b, s }: { b: Band; s: Summary }) {
  const f = b.figure, sum = (n: number) => words(f?.type, n, { decimals: f?.decimals }), count = tx(s.count) || t("cases");
  const lines = b.groups ?? [], part = b.part, much = part ? (f ? share(part.sum, b.sum) : share(part.count, b.count)) : 0;
  const amount = (n: number, c: number, cls: string) => <div className={"cl-amount " + cls}><b>{f ? sum(n) : c.toLocaleString()}</b><span>{f ? f.unit : count}</span></div>;
  return (
    <section className={"cl-band" + (lines.length ? "" : " cl-short")}>
      <div className="cl-all">
        <div className="cl-of">{[tx(s.label) || t("Total"), f && `${b.count.toLocaleString()} ${count}`].filter(Boolean).join(" · ")}</div>
        {amount(b.sum, b.count, "")}
        {part && <>
          <div className="cl-of">{tx(part.label)}{f && ` ${part.count.toLocaleString()} ${count}`}</div>
          {amount(part.sum, part.count, "cl-part")}
          <div className="cl-bar" aria-hidden><i style={{ width: `${Math.min(100, Math.max(0, much))}%` }} /></div>
          <div className="cl-of">{(tx(s.part?.of) ? `{n}% ${tx(s.part?.of)}` : t("{n}% of the total")).replace("{n}", much.toLocaleString(undefined, { minimumFractionDigits: 1, maximumFractionDigits: 1 }))}</div></>}
      </div>
      {lines.length > 0 && <>
        <div className="cl-ring" aria-hidden style={{ background: `conic-gradient(${arcs(lines, b.count)})` }}><div><b>{b.count.toLocaleString()}</b><span>{count}</span></div></div>
        <ul className="cl-lines">{lines.map((g, i) => { const p = Math.round(share(g.count, b.count)); return (
          <li key={i} className={tone(g.color)}>
            <i aria-hidden /><span className="cl-n">{markName(g)}</span><span className="cl-c">{g.count.toLocaleString()}</span>
            <span className="cl-p">{p}%</span><span className="cl-bar" aria-hidden><i style={{ width: `${p}%` }} /></span>{f && <span className="cl-a">{sum(g.sum)}</span>}
          </li>); })}</ul></>}
    </section>
  );
}
