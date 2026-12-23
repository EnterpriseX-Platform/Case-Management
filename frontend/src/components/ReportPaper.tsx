"use client";
// A report as a sheet of paper, from what the server worked out: the same
// words and numbers the PDF, Word and Excel files hold.
import Link from "@/components/TLink";
import type { DocBlock, DocChart, DocTable, ReportDoc, Signer } from "@/app/dashboards/reports/doc";
import { GroupedBars, Lines, NamedBars, Series } from "@lowcode/dashboards/Charts";
import RichText from "@lowcode/ui/RichText";
import { money } from "@lowcode/core/format";
import { t } from "@/lib/i18n";

const COLORS = ["var(--series-1)", "var(--series-2)", "var(--series-3)", "var(--series-4)", "var(--series-5)"];

/** wrap: what the builder puts around each block. */
export default function ReportPaper({ doc, wrap }: { doc: ReportDoc; wrap?: (b: DocBlock, body: React.ReactNode) => React.ReactNode }) {
  return (
    <article className={"rpp" + (doc.wide ? " wide" : "")} lang={doc.lang}>
      <Top doc={doc} />
      {doc.blocks.map((b) => { const body = <Part b={b} doc={doc} />; return wrap ? wrap(b, body) : <div key={b.id}>{body}</div>; })}
    </article>
  );
}

export function Top({ doc }: { doc: Pick<ReportDoc, "head" | "name" | "period" | "asked"> }) {
  return <header className="rpp-top">
    {doc.head && <>
      {doc.head.picture && /* eslint-disable-next-line @next/next/no-img-element */ <img src={doc.head.picture} alt="" />}
      {doc.head.org && <b>{doc.head.org}</b>}{doc.head.unit && <span>{doc.head.unit}</span>}</>}
    <h2>{doc.name}</h2><p>{doc.period}</p>
    {doc.asked.length > 0 && <p className="small">{doc.asked.map((a) => `${a.label}: ${a.value}`).join(" ,  ")}</p>}
  </header>;
}

export function Part({ b, doc }: { b: DocBlock; doc: Pick<ReportDoc, "values" | "lang"> }) {
  if (b.type === "break") return <div className="rpp-break"><span>{t("Start a new page")}</span></div>;
  if (b.type === "heading") return <h3 className="rpp-h">{b.title || " "}</h3>;
  if (b.type === "text") return <RichText text={b.text} fill={{ values: doc.values }} />;
  if (b.type === "sign") return <Sign of={b.sign ?? []} th={doc.lang !== "en"} />;
  return (
    <section className="rpp-data">
      {b.title && <h4>{b.title}</h4>}
      {b.err ? <p className="late-t small">{b.err}</p> : b.figures ? <dl className="rpp-fig">{b.figures.map((f, i) => <div key={i}><dt>{f.label}</dt><dd>{f.value}</dd>{f.below && <dd className="small muted">{f.below}</dd>}</div>)}</dl>
        : b.chart ? <Chart c={b.chart} /> : b.table && <Table tb={b.table} />}
      {b.note && <p className="small muted">{b.note}</p>}
    </section>
  );
}

function Chart({ c }: { c: DocChart }) {
  if (!c.labels.length) return <p className="small muted">{t("No data for this period")}</p>;
  // a figure, the same one earlier and its target have one colour
  const own = c.series.filter((s) => !s.earlier && !s.goal).length || 1;
  const series: Series[] = c.series.map((s, i) => ({ key: String(i), label: s.name, color: COLORS[(i % own) % COLORS.length], earlier: s.earlier, goal: s.goal, percent: s.percent, say: s.money ? money : undefined }));
  const data = c.labels.map((_, i) => ({ x: String(i), values: Object.fromEntries(c.series.map((s, j) => [String(j), s.values[i] ?? 0])) }));
  const name = (x: string) => c.labels[Number(x)] ?? "";
  if (c.kind === "names") return <NamedBars data={data} series={series} xLabel={name} />;
  const C = c.kind === "lines" ? Lines : GroupedBars;
  return <C data={data} series={series} xLabel={name} height={220} />;
}

function Table({ tb }: { tb: DocTable }) {
  if (!tb.rows.length) return <p className="small muted">{t("No data for this period")}</p>;
  return <div className="tbl-wrap" tabIndex={0} role="region" aria-label={t("Table")}><table className="tbl db-tbl"><thead><tr>{tb.head.map((h, i) => <th key={i} className={tb.num[i] ? "num" : ""}>{h}</th>)}</tr></thead>
    <tbody>{tb.rows.map((r, i) => <tr key={i}>{r.map((v, j) => <td key={j} className={tb.num[j] ? "num" : ""}>{!j && tb.cases?.[i] ? <Link href={`/cases/${tb.cases[i]}`}>{v}</Link> : v}</td>)}</tr>)}</tbody></table></div>;
}

const Sign = ({ of, th }: { of: Signer[]; th: boolean }) => (
  <div className="rpp-sign">{of.map((s, i) => <div key={i}><span>{th ? "ลงชื่อ" : "Signed"} <i /> {s.role}</span><span>( {s.name || <i />} )</span>{s.post && <span>{s.post}</span>}</div>)}</div>
);
