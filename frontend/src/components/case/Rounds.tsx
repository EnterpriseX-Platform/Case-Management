"use client";
// How far a step is that comes back by the calendar: which rounds are in,
// which is open, and when the next ones open.
import Link from "@/components/TLink";
import type { Repeated, RoundView } from "@/lib/api";
import { t } from "@/lib/i18n";
import { repeatWords } from "@/lib/steps";
import { date } from "@lowcode/core/format";

const line = (r: RoundView) => r.state === "done" ? `${t("Handed in")}${r.at ? ` ${date(r.at)}` : ""}${r.late ? `, ${t("late")}` : ""}` : r.state === "waiting" ? `${t("Opens on")} ${date(r.opens)}` : `${t(r.state === "late" ? "Overdue since" : "Due")} ${date(r.due)}`;

export default function Rounds({ list, mine }: { list: Repeated[]; /** work the reader does */ mine: string[] }) {
  return <>{list.map((x) => <section key={x.node} className="card rd">
    <h3>{x.name}<span className="small muted">{repeatWords(x)}, {t("Handed in")} {x.rounds.filter((r) => r.state === "done").length}/{x.rounds.length}</span></h3>
    <ol>{x.rounds.map((r) => <li key={r.no} className={`rd-${r.state}`}><b>{t("Round no.")} {r.no}</b>{line(r)}
      {r.state === "done" && r.by && <div className="muted">{r.by}</div>}{r.state !== "done" && r.state !== "waiting" && r.work && mine.includes(r.work) && <div><Link href={`/work/${r.work}`}>{t("Do this step")}</Link></div>}</li>)}</ol>
  </section>)}</>;
}
