"use client";
// Giving points, confirming what a group said, and reading the result.
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { OUTCOMES, Outcome, Points, scaleOf, ScoreSheet, total, weights, wrongPoints } from "@lowcode/flow/scores";

/** The points one member gives; the score is worked out while filling in. */
export function GivePoints({ s, value, onChange, tried }: { s: ScoreSheet; value?: Points; onChange: (x: Points) => void; tried: boolean }) {
  const max = scaleOf(s), whole = max <= 10 ? Array.from({ length: max + 1 }, (_, i) => i) : undefined, sum = total(s, value), bad = tried ? wrongPoints(s, value) : [], w = weights(s);
  return (
    <section className="fl-score" aria-label={t("Your points")}>
      <h3>{t("Your points")}</h3>
      {s.criteria!.map((c) => (
        <fieldset key={c.key} className={bad.includes(c.key) ? "bad" : ""}>
          <legend><b>{c.name}</b><span className="small muted">{t("Weight")} {Math.round((c.weight / w) * 1000) / 10}%</span></legend>
          {c.help && <p className="small muted">{c.help}</p>}
          {whole ? <div className="fl-pts-r">{whole.map((n) => <label key={n} className={value?.[c.key] === n ? "on" : ""}><input type="radio" name={"p-" + c.key} checked={value?.[c.key] === n} onChange={() => onChange({ ...value, [c.key]: n })} />{n}</label>)}</div>
            : <label className="fl-pts-n"><input type="number" min={0} max={max} step="any" aria-label={c.name} value={value?.[c.key] ?? ""} onChange={(x) => onChange({ ...value, [c.key]: x.target.value === "" ? undefined : Number(x.target.value) })} /> {t("of")} {max}</label>}
          {bad.includes(c.key) && <div className="ferr">{t("Give points between 0 and")} {max}</div>}
        </fieldset>
      ))}
      <p aria-live="polite">{t("Your score")}: <b>{sum === undefined ? "—" : `${sum} / 100`}</b></p>
    </section>
  );
}

const known = (n?: number): n is number => typeof n === "number";

/**
 * What a group said together: averages, how far apart, and who gave what.
 * How much of it there is depends on who reads: a member sees the own points
 * beside those of all, who opened the case only how it ended.
 */
export function ScoreResult({ s }: { s: ScoreSheet }) {
  const x = s.tally;
  if (!x) return null;
  const is = s.outcome ?? x.outcome, crit = x.criteria?.length ? s.criteria ?? [] : [], rows = s.rows ?? [], own = s.view === "own";
  const facts = [known(s.pass) && `${t("Pass mark")} ${s.pass}`, known(x.score.low) && `${t("lowest")} ${x.score.low}`, known(x.score.high) && `${t("highest")} ${x.score.high}`, known(x.score.around) && `${t("spread")} ±${x.score.around}`].filter(Boolean);
  return (
    <div className="fl-score-r">
      <p className="fl-score-h">{is && <b className={"fl-tag" + (is === "fail" ? " fl-warn" : "")}>{s.names?.[is] ?? is}</b>} <b className="nw">{x.score.average} / 100</b> {facts.length > 0 && <span className="small muted">{facts.join(", ")}</span>}</p>
      {s.outcome && x.outcome && s.outcome !== x.outcome && <p className="small">{t("The marks alone say")}: {s.names[x.outcome] ?? x.outcome}. {s.by} {t("changed the outcome")}{s.why && `: “${s.why}”`}</p>}
      {crit.length > 0 && <div className="ro-scroll" tabIndex={0} role="group" aria-label={t("Points by criterion")}><table className="tbl fl-score-t"><thead><tr><th>{t("Criterion")}</th><th className="r">{t("Average")}</th><th className="r">{t("Lowest – highest")}</th>{rows.map((r, i) => <th key={i} className="r">{own ? t("Your points") : r.who}</th>)}</tr></thead>
        <tbody>{crit.map((c, i) => { const y = x.criteria[i]; return <tr key={c.key}><td>{c.name}{y?.under && <span className="fl-tag fl-warn">{t("below the lowest allowed")} {c.min}</span>}</td><td className="r">{y?.average}</td><td className="r nw">{known(y?.low) && `${y.low} – ${y.high}`}</td>{rows.map((r, j) => <td key={j} className="r">{r.scores[c.key]}</td>)}</tr>; })}
          <tr><th scope="row">{t("Score of 100")}</th><td className="r"><b>{x.score.average}</b></td><td className="r nw">{known(x.score.low) && `${x.score.low} – ${x.score.high}`}</td>{rows.map((r, j) => <td key={j} className="r"><b>{r.total}</b></td>)}</tr></tbody></table></div>}
      {rows.some((r) => r.text) && <ul className="fl-said-l">{rows.filter((r) => r.text).map((r, i) => <li key={i} className="small"><b>{own ? t("Your remark") : r.who}</b> “{r.text}” {r.at && <span className="muted">{dt(r.at)}</span>}</li>)}</ul>}
      {own && <p className="small muted">{t("You see your own points. Those of the others are read by whoever manages the case.")}</p>}
    </div>
  );
}

/** The chair takes the outcome over or changes it with a reason. */
export function ConfirmOutcome({ s, of, is, why, onChange, tried }: { s: ScoreSheet; /** members asked */ of: number; is?: Outcome; why?: string; onChange: (is: Outcome, why: string) => void; tried: boolean }) {
  const now = is ?? s.tally!.outcome, changed = now !== s.tally!.outcome;
  return (
    <section className="fl-score">
      <h3>{t("What the members said")}</h3>
      <p className="small muted">{t("Answered")} {s.tally!.answered}/{of}{s.tally!.answered < of && `, ${t("The others can still answer until you confirm.")}`}</p>
      <ScoreResult s={s} />
      <fieldset><legend><b>{t("Outcome")}</b></legend>
        <div className="fl-pts-r">{OUTCOMES.filter((o) => s.names[o]).map((o) => <label key={o} className={now === o ? "on" : ""}><input type="radio" name="outcome" checked={now === o} onChange={() => onChange(o, why ?? "")} />{s.names[o]}</label>)}</div></fieldset>
      <label className="fld"><span className="fld-l">{t(changed ? "Why the outcome is changed" : "Remark")}{changed && " *"}</span><textarea rows={2} maxLength={5000} value={why ?? ""} onChange={(x) => onChange(now, x.target.value)} /></label>
      {tried && changed && !why?.trim() && <div className="ferr">{t("Write why the outcome is changed")}</div>}
    </section>
  );
}
