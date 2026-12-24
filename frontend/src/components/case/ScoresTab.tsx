"use client";
// The tab "scores" of a case: what a group said, for who may read it. The
// server leaves out what a person may not see; what is not here is not known.
import Link from "@/components/TLink";
import { ScoreResult } from "@/components/Scores";
import type { GroupState, Work } from "@/lib/api";
import { t } from "@/lib/i18n";

/** Answered of all asked, for the name of the tab: only while somebody is still waited for or when it says how many took part. */
export const answeredOf = (list?: GroupState[] | null) => { const g = list?.filter((x) => x.score && x.total > 0).at(-1); return g ? `${g.answered}/${g.total}` : ""; };
/** Whether a case has a group that is read on a tab of its own. */
export const scoresApart = (list?: GroupState[] | null) => !!list?.some((g) => g.score?.after);

export default function ScoresTab({ list, mine = [] }: { list: GroupState[]; /** open work of the reader */ mine?: Work[] }) {
  return <>{list.filter((g) => g.score).map((g, i) => {
    const now = mine.find((w) => g.node && w.node === g.node);
    return (
      <section key={g.node ?? i} className="card">
        <div className="fl-score-top"><h3>{g.step}</h3>{g.total > 0 && <span className="small muted">{t("Answered")} {g.answered}/{g.total}</span>}{now && <Link className="btn" href={`/work/${now.id}`}>{t("Give your answer")}</Link>}</div>
        <ScoreResult s={g.score!} going={!g.done} />
      </section>);
  })}</>;
}
