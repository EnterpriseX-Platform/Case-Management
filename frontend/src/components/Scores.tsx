"use client";
// Giving points, confirming what a group said, and reading the result.
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { marksOf, OUTCOMES, Outcome, Points, rulesLine, scaleOf, ScoreSheet, soFar, total, weights, wrongPoints } from "@lowcode/flow/scores";

/** The points one member gives; the score is worked out while filling in. */
export function GivePoints({ s, of, value, onChange, tried }: { s: ScoreSheet; /** members asked */ of: number; value?: Points; onChange: (x: Points) => void; tried: boolean }) {
  const max = scaleOf(s), low = s.low ?? 0, whole = marksOf(s), sum = total(s, value), bad = tried ? wrongPoints(s, value) : [], w = weights(s);
  if (s.look === "table") return <MarkTable s={s} of={of} value={value} onChange={onChange} bad={bad} />;
  return (
    <section className="fl-score" aria-label={t("Your points")}>
      <h3>{t("Your points")}</h3>
      {s.criteria!.map((c) => (
        <fieldset key={c.key} className={bad.includes(c.key) ? "bad" : ""}>
          <legend><b>{c.name}</b><span className="small muted">{t("Weight")} {Math.round((c.weight / w) * 1000) / 10}%</span></legend>
          {c.help && <p className="small muted">{c.help}</p>}
          {whole ? <div className="fl-pts-r">{whole.map((n) => <label key={n} className={value?.[c.key] === n ? "on" : ""}><input type="radio" name={"p-" + c.key} checked={value?.[c.key] === n} onChange={() => onChange({ ...value, [c.key]: n })} />{n}</label>)}</div>
            : <label className="fl-pts-n"><input type="number" min={low} max={max} step="any" aria-label={c.name} value={value?.[c.key] ?? ""} onChange={(x) => onChange({ ...value, [c.key]: x.target.value === "" ? undefined : Number(x.target.value) })} /> {t("of")} {max}</label>}
          {bad.includes(c.key) && <div className="ferr">{between(low, max)}</div>}
        </fieldset>
      ))}
      {s.legend && <p className="small muted">{s.legend}</p>}
      <p aria-live="polite">{t("Your score")}: <b>{sum === undefined ? "—" : `${sum} / 100`}</b></p>
    </section>
  );
}

const between = (low: number, max: number) => (low ? t("Give points from {} to {}").replace("{}", String(low)).replace("{}", String(max)) : `${t("Give points between 0 and")} ${max}`);

/**
 * The criteria under each other with a round mark per point. The marks of a
 * criterion are one group of radio buttons, so the arrow keys move between
 * them; on a phone each criterion is a block with its marks under it.
 */
function MarkTable({ s, of, value, onChange, bad }: { s: ScoreSheet; of: number; value?: Points; onChange: (x: Points) => void; bad: string[] }) {
  const max = scaleOf(s), low = s.low ?? 0, whole = marksOf(s), w = weights(s), rules = rulesLine(s, of, t), put = (k: string, n?: number) => onChange({ ...value, [k]: n });
  return (
    <section className="fl-score fl-mt" aria-label={t("Your points")}>
      {rules && <p className="small muted">{rules}</p>}
      <table><thead><tr><th scope="col">{t("Criteria judged")}</th><th scope="col" className="r">{t("Weight")}</th>{whole ? whole.map((n) => <th key={n} scope="col" className="m">{n}</th>) : <th scope="col">{t("Points")}</th>}</tr></thead>
        <tbody>{s.criteria!.map((c) => (
          <tr key={c.key} className={bad.includes(c.key) ? "bad" : undefined}>
            <th scope="row"><span>{c.name}</span>{c.min !== undefined && <span className="fl-tag" title={`≥ ${c.min}/${max}`}>{t("Required criterion")}</span>}{c.help && <small className="muted">{c.help}</small>}{bad.includes(c.key) && <span className="ferr">{between(low, max)}</span>}</th>
            <td className="r">{Math.round((c.weight / w) * 1000) / 10}%</td>
            {whole ? whole.map((n) => <td key={n} className="m"><label><input type="radio" name={"p-" + c.key} aria-label={`${c.name}: ${n}/${max}`} checked={value?.[c.key] === n} onChange={() => put(c.key, n)} /><span aria-hidden>{n}</span></label></td>)
              : <td className="n"><input type="number" min={low} max={max} step="any" aria-label={c.name} value={value?.[c.key] ?? ""} onChange={(x) => put(c.key, x.target.value === "" ? undefined : Number(x.target.value))} /> {t("of")} {max}</td>}
          </tr>))}</tbody>
        <tfoot><tr><th scope="row">{t("Weighted score")}</th><td colSpan={1 + (whole?.length ?? 1)} aria-live="polite">{soFar(s, value)}%</td></tr></tfoot></table>
      {s.legend && <p className="small muted fl-lg">{s.legend}</p>}
    </section>
  );
}

const known = (n?: number): n is number => typeof n === "number";

/**
 * What a group said together: averages, how far apart, and who gave what.
 * How much of it there is depends on who reads: a member sees the own points
 * beside those of all, who opened the case only how it ended.
 */
export function ScoreResult({ s, going }: { s: ScoreSheet; /** others still answer */ going?: boolean }) {
  const x = s.tally;
  if (!x) return null;
  const is = s.outcome ?? x.outcome, crit = x.criteria?.length ? s.criteria ?? [] : [], rows = s.rows ?? [], own = s.view === "own";
  const facts = [known(s.pass) && `${t("Pass mark")} ${s.pass}`, known(x.score.low) && `${t("lowest")} ${x.score.low}`, known(x.score.high) && `${t("highest")} ${x.score.high}`, known(x.score.around) && `${t("spread")} ±${x.score.around}`].filter(Boolean);
  const words = rows.flatMap((r) => (r.said?.length ? r.said.map((y) => ({ ...y, r })) : r.text ? [{ key: "", label: "", text: r.text, r }] : []));
  return (
    <div className="fl-score-r">
      <p className="fl-score-h">{going && <span>{t("So far")}</span>} {is && <b className={"fl-tag" + (is === "fail" ? " fl-warn" : "")}>{s.names?.[is] ?? is}</b>} <b className="nw">{x.score.average} / 100</b> {facts.length > 0 && <span className="small muted">{facts.join(", ")}</span>}</p>
      {s.outcome && x.outcome && s.outcome !== x.outcome && <p className="small">{t("The marks alone say")}: {s.names[x.outcome] ?? x.outcome}. {s.by} {t("changed the outcome")}{s.why && `: “${s.why}”`}</p>}
      {crit.length > 0 && <div className="ro-scroll" tabIndex={0} role="group" aria-label={t("Points by criterion")}><table className="tbl fl-score-t"><thead><tr><th>{t("Criterion")}</th><th className="r">{t("Average")}</th><th className="r">{t("Lowest – highest")}</th>{rows.map((r, i) => <th key={i} className="r">{own ? t("Your points") : r.who}</th>)}</tr></thead>
        <tbody>{crit.map((c, i) => { const y = x.criteria[i]; return <tr key={c.key}><td>{c.name}{y?.under && <span className="fl-tag fl-warn">{t("below the lowest allowed")} {c.min}</span>}</td><td className="r">{y?.average}</td><td className="r nw">{known(y?.low) && `${y.low} – ${y.high}`}</td>{rows.map((r, j) => <td key={j} className="r">{r.scores[c.key]}</td>)}</tr>; })}
          <tr><th scope="row">{t("Score of 100")}</th><td className="r"><b>{x.score.average}</b></td><td className="r nw">{known(x.score.low) && `${x.score.low} – ${x.score.high}`}</td>{rows.map((r, j) => <td key={j} className="r"><b>{r.total}</b></td>)}</tr></tbody></table></div>}
      {words.length > 0 && <ul className="fl-said-l">{words.map(({ r, label, text }, i) => <li key={i} className="small"><b>{own ? t("Your remark") : r.who}</b> {label ? `${label}: ${text}` : `“${text}”`} {r.at && <span className="muted">{dt(r.at)}</span>}</li>)}</ul>}
      {!!s.waiting?.length && <p className="small muted">{t("Not answered yet")}: {s.waiting.join(", ")}</p>}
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
