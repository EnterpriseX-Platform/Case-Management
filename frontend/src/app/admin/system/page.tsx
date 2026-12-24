"use client";
// The state of the system, only to read: how much there is, whether e-mail
// goes out, the last backup; and which pages and apps are used, without names.
import { useState } from "react";
import { GroupedBars } from "@lowcode/dashboards/Charts";
import Dropdown from "@lowcode/ui/Dropdown";
import { SYSTEM_APPS } from "@/lib/menus";
import { Err, Field, Page } from "@/components/ui";
import { api } from "@/lib/api";
import { tx } from "@/lib/app";
import { date, dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { byPlace, PageUse, sizeOf } from "@/lib/pageuse";
import { said } from "@lowcode/core/said";
import { useLoad } from "@lowcode/core/useLoad";
import Figures from "@/components/Figures";
import Nothing from "@/components/Nothing";

type State = {
  at: string; since: string; cases: number; people: number; files: Record<string, { n: number; bytes: number }>; toScan: number;
  waiting: number; oldest?: string; failed: number; lastError?: string; mail: { ready: boolean; sender?: string; ok: boolean };
  hold?: { why: string; by: string; at: string; mine: boolean };
  whole?: { database: number; version?: string; tenants: number; looked: boolean; backup?: { at: string; bytes: number }; drill?: { at: string; ok: boolean; backup: string } };
};
const PLACE: Record<string, string> = { db: "in the database", dir: "in a folder of the server", s3: "in the file store" };
const DAY = 86400_000;

/** One line: what, how it is (in words, the colour only helps), and the facts. */
function Line({ what, how, bad, children }: { what: string; how?: string; bad?: boolean; children?: React.ReactNode }) {
  return <tr><th scope="row">{what}</th>{how && <td><b className={bad ? "sy-bad" : "sy-ok"}>{how}</b></td>}<td colSpan={how ? 1 : 2}>{children}</td></tr>;
}

/** After a restore nothing leaves the system until somebody has looked. */
function Held({ h, done }: { h: NonNullable<State["hold"]>; done: () => void }) {
  const [why, setWhy] = useState(""), [busy, setBusy] = useState(false), [e, setE] = useState<string>();
  const release = () => { setBusy(true); setE(undefined); api.put("/api/system-hold", { on: false, why }).then(done).catch((x) => setE(said(x))).finally(() => setBusy(false)); };
  return <section className="card" role="status"><h3>{t("Calls, e-mails and deadlines are held")}</h3>
    <p>{t("Nothing leaves the system and no deadline comes until somebody lets it run again. People can work.")}</p>
    <p className="small muted">{t("Since")} {dt(h.at)}: {h.why}</p>
    <Err e={e} />
    {h.mine ? <><Field label={t("What was looked at")}><input value={why} onChange={(x) => setWhy(x.target.value)} /></Field>
      <button type="button" className="btn" disabled={busy || !why.trim()} onClick={release}>{t("Let everything run again")}</button></>
      : <p>{t("Who looks after the whole installation can let it run again.")}</p>}
  </section>;
}

function StateTab() {
  const { data: s, error, reload } = useLoad(() => api.get<State>("/api/system-state"));
  if (!s) return <Err e={error} />;
  const files = Object.entries(s.files ?? {}), w = s.whole, m = s.mail;
  const late = !!s.oldest && new Date(s.at).getTime() - new Date(s.oldest).getTime() > 3600_000;
  const old = !!w?.backup && new Date(s.at).getTime() - new Date(w.backup.at).getTime() > 2 * DAY;
  return <>
    <p className="small muted">{t("As of")} {dt(s.at)}. {t("This server works since")} {dt(s.since)}</p>
    {s.hold && <Held h={s.hold} done={reload} />}
    <Figures label={t("How much there is")} list={[{ label: t("Cases"), value: s.cases.toLocaleString() }, { label: t("People with an account"), value: s.people.toLocaleString() },
      { label: t("E-mails waiting to be sent"), value: s.waiting.toLocaleString(), tone: late ? "warn" : undefined }, { label: t("Not delivered"), value: s.failed.toLocaleString(), tone: s.failed ? "bad" : undefined }]} />
    <section className="card"><h3>{t("E-mail")}</h3><table className="tbl sy"><tbody>
      <Line what={t("Mail server")} how={!m.ready ? t("Not set up") : m.ok ? t("Answers") : t("Does not answer")} bad={!m.ready || !m.ok}>{m.ready ? <>{t("Sends as")} {m.sender}</> : t("No e-mail leaves the system until the mail server is set up.")}</Line>
      {s.waiting > 0 && <Line what={t("Waiting to be sent")} how={s.waiting.toLocaleString()} bad={late}>{s.oldest && <>{t("The first one since")} {dt(s.oldest)}</>}</Line>}
      {s.failed > 0 && <Line what={t("Not delivered")} how={s.failed.toLocaleString()} bad={s.failed > 0}>{s.lastError && <span className="sy-err">{t("Last error")}: {s.lastError}</span>}</Line>}
    </tbody></table></section>
    <section className="card mt"><h3>{t("Space used")}</h3><table className="tbl sy"><tbody>
      <Line what={t("Files")}>{files.length ? files.map(([k, x]) => <div key={k}>{x.n.toLocaleString()} {t("files")}, {sizeOf(x.bytes)} {PLACE[k] && t(PLACE[k])}</div>) : "0"}</Line>
      {s.toScan > 0 && <Line what={t("Files waiting for the virus check")}>{s.toScan.toLocaleString()}</Line>}
      {!!w?.database && <Line what={t("Size of the database")}>{sizeOf(w.database)}{w.tenants > 1 && ` ${t("all organisations together")}`}<span className="dev-only small muted"> PostgreSQL {w.version}</span></Line>}
    </tbody></table></section>
    {w && <section className="card mt"><h3>{t("Backup")}</h3><table className="tbl sy"><tbody>
      {w.backup ? <Line what={t("Last backup")} how={old ? t("Older than two days") : t("In order")} bad={old}>{dt(w.backup.at)}, {sizeOf(w.backup.bytes)}</Line>
        : <Line what={t("Last backup")} how={w.looked ? t("None found") : t("Cannot be seen from here")} bad={w.looked}>{w.looked ? t("The folder of the backups is empty.") : t("Ask who runs the server. This page shows the date when the server may read the folder of the backups.")}</Line>}
      {w.drill ? <Line what={t("Last practice of a restore")} how={w.drill.ok ? t("It worked") : t("It found problems")} bad={!w.drill.ok}>{date(w.drill.at)} {t("with the backup of")} {dt(w.drill.backup)}</Line>
        : <Line what={t("Last practice of a restore")} how={t("Not practised yet")} bad>{t("Only a backup that was read back once is sure to help.")}</Line>}
    </tbody></table></section>}
  </>;
}

function Bars({ rows, total }: { rows: { key: string; label: string; n: number; tech?: string }[]; total: number }) {
  const most = Math.max(1, ...rows.map((r) => r.n));
  return <table className="tbl sy-use"><tbody>{rows.map((r) => <tr key={r.key}>
    <th scope="row">{r.label}{r.tech && <span className="dev-only small muted"> {r.tech}</span>}</th>
    <td aria-hidden><i style={{ width: `${(r.n / most) * 100}%` }} /></td>
    <td className="r">{r.n ? r.n.toLocaleString() : t("Not opened")}</td><td className="r muted">{total ? Math.round((r.n / total) * 100) : 0}%</td></tr>)}</tbody></table>;
}

function UseTab() {
  const [days, setDays] = useState("30");
  const { data: u, error } = useLoad(() => api.get<PageUse>(`/api/page-use?days=${days}`), [days]);
  const places = u ? byPlace(u.pages, SYSTEM_APPS.flatMap((w) => w.items)) : [];
  return <><Err e={error} />
    <div className="sy-top"><span className="va-dd"><Dropdown value={days} options={["7", "30", "90", "365"].map((d) => ({ value: d, label: `${d} ${t("days")}` }))} onChange={(v) => v && setDays(v)} /></span>
      <p className="small muted">{t("Counts how often a page was opened. Who opened it is not kept.")}</p></div>
    {u && !u.total && <Nothing title={t("Nothing was counted in this time yet.")}>{t("Choose a longer time.")}</Nothing>}
    {u && u.total > 0 && <>
      <section className="card"><h3>{t("Pages opened per day")}</h3><GroupedBars data={u.days.map((d) => ({ x: d.key, values: { n: d.n } }))} series={[{ key: "n", label: t("Pages opened"), color: "var(--series-1)" }]} xLabel={(x) => date(x)} /></section>
      {u.apps.length > 0 && <section className="card mt"><h3>{t("Apps")}</h3><Bars total={u.total} rows={u.apps.map((a) => ({ key: a.key, label: tx(a.name) || a.key, n: a.n }))} /></section>}
      <section className="card mt"><h3>{t("Pages")}</h3><Bars total={u.total} rows={places.map((p) => ({ key: p.keys[0], label: t(p.label), n: p.n, tech: p.keys.join(", ") }))} /></section>
    </>}
  </>;
}

export default function SystemPage() {
  const [tab, setTab] = useState<"state" | "use">("state");
  return <Page title={t("State of the system")}>
    <div className="tabs"><button className={tab === "state" ? "on" : ""} onClick={() => setTab("state")}>{t("State now")}</button>
      <button className={tab === "use" ? "on" : ""} onClick={() => setTab("use")}>{t("What is used")}</button></div>
    {tab === "state" ? <StateTab /> : <UseTab />}
  </Page>;
}
