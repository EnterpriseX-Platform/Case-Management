"use client";
// Data sets of the app: which cases and columns other systems read, how they
// connect, and what of it is open to everybody.
import { useEffect, useState } from "react";
import DataRowsTable from "@/components/DataRows";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import Nothing from "@/components/Nothing";
import { Err, Field } from "@/components/ui";
import { useDialog } from "@lowcode/ui/useDialog";
import { dashFields, RuleList, Subject } from "@lowcode/ui/RuleList";
import { api } from "@/lib/api";
import { part, tx, withPart } from "@/lib/app";
import { addressOf, BASE, Choice, columnsOf, Dataset, LICENCES, Open, OpenState, OpenTable, Rows, tidy, withColumns } from "@/lib/datasets";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { tenant } from "@/lib/tenant";
import { useLoad } from "@lowcode/core/useLoad";
import type { Shared } from "./page";

export function DataTab(s: Shared) {
  const { c, d, edit, readOnly, nameOf } = s, sets = c.datasets ?? [];
  const dlg = useDialog();
  const [at, setAt] = useState<string>();
  const { data: subjects } = useLoad(() => api.get<Subject[]>("/api/dashboards/fields").catch(() => [] as Subject[]));
  const { data: open, reload } = useLoad(() => api.get<OpenState[]>(`/api/apps/${d.key}/open-data`).catch(() => [] as OpenState[]), [d.key, d.live]);
  const cur = sets.find((x) => x.key === at);
  const put = (k: string, p: Partial<Dataset>) => edit((x) => ({ ...x, datasets: (x.datasets ?? []).map((y) => (y.key === k ? tidy({ ...y, ...p }) : y)) }));
  const add = () => {
    const process = c.parts?.[0]?.process ?? "", name = nameOf(process), key = addressOf(process, sets.map((x) => x.key));
    edit({ ...c, datasets: [...sets, { key, name, process, columns: BASE.slice(0, 5).map(([field, l]) => ({ field, label: t(l) })) }] }); setAt(key);
  };
  const remove = async (x: Dataset) => { if (await dlg.confirm(`${t("Delete the data set")} “${x.name}”?`, { ok: t("Delete"), danger: true, body: t("Reports made with it stop getting new data once the app is published.") })) { edit({ ...c, datasets: sets.filter((y) => y.key !== x.key) }); setAt(undefined); } };
  if (cur) return <Edit key={cur.key} s={s} x={cur} sets={sets} subjects={subjects ?? []} put={(p) => { put(cur.key, p); if (p.key) setAt(p.key); }} onBack={() => setAt(undefined)} onDelete={() => void remove(cur)} dialog={dlg.node} />;
  return <section className="card">{dlg.node}
    <h3>{t("Data sets for other programs")}</h3>
    <p className="small muted">{t("A data set is a table of cases that Power BI, Excel or another system reads by itself. It shows only what the account that reads may see, and it is published together with the app.")}</p>
    {sets.length > 0 ? <div className="tbl-wrap"><table className="tbl"><thead><tr><th>{t("Name")}</th><th>{t("Case type")}</th><th>{t("Columns")}</th><th>{t("Open to everybody")}</th></tr></thead>
      <tbody>{sets.map((x) => { const o = open?.find((y) => y.key === x.key); return <tr key={x.key}><td><button className="link" onClick={() => setAt(x.key)}>{x.name}</button></td><td>{nameOf(x.process)}</td><td>{x.columns.length}</td>
        <td>{!x.open ? "–" : o ? t(o.state === "open" ? "Open" : "Waits for a second person") : t("After the app is published")}</td></tr>; })}</tbody></table></div>
      : <Nothing small level={3} title={t("No data set yet")} actions={!readOnly && <button type="button" className="btn-o" disabled={!c.parts?.length} onClick={add}>{t("Add a data set")}</button>}>{t("Choose a kind of case and the columns; the other program gets an address to read from.")}</Nothing>}
    {!readOnly && sets.length > 0 && <button className="btn-o" disabled={!c.parts?.length} onClick={add}>{t("Add a data set")}</button>}
    {!!open?.length && <OpenList app={d.key} list={open} reload={reload} />}
  </section>;
}

/** Open data of the release in use: a second person lets it out, and it can be taken back at once. */
function OpenList({ app, list, reload }: { app: string; list: OpenState[]; reload: () => void }) {
  const [e, setE] = useState<string>();
  const dlg = useDialog();
  const decide = async (x: OpenState, yes: boolean) => {
    if (await dlg.confirm(`${t(yes ? "Open to everybody" : "Take back")}: ${x.name}?`, { ok: t(yes ? "Approve" : "Take back"), danger: !yes, body: t(yes ? "Anybody can download it from the public pages. Look at the preview of the data set first." : "It leaves the public pages at once. Copies people already have stay with them.") }))
      api.post(`/api/apps/${app}/open-data/${x.key}`, { open: yes }).then(() => { setE(undefined); reload(); }).catch((y) => setE(y.message));
  };
  return <div className="mt2">{dlg.node}<h3>{t("Open data in the app people use now")}</h3><Err e={e} />
    <div className="tbl-wrap"><table className="tbl"><tbody>{list.map((x) => <tr key={x.key}><td>{x.name}</td><td>{x.state === "open" ? <>{t("Open")} <span className="small muted">{x.by} {dt(x.at)}</span></> : t("Waits for a second person")}</td>
      <td className="r">{x.mayApprove && <button className="btn" onClick={() => void decide(x, true)}>{t("Approve")}</button>}{x.mayEnd && <button className="link danger" onClick={() => void decide(x, false)}>{t("Take back")}</button>}
        {x.state === "wait" && !x.mayApprove && <span className="small muted">{t("Somebody who approves releases, but did not ask for this one, has to approve it.")}</span>}</td></tr>)}</tbody></table></div></div>;
}

function Edit({ s, x, sets, subjects, put, onBack, onDelete, dialog }: { s: Shared; x: Dataset; sets: Dataset[]; subjects: Subject[]; put: (p: Partial<Dataset>) => void; onBack: () => void; onDelete: () => void; dialog: React.ReactNode }) {
  const { c, d, readOnly, nameOf } = s;
  const { data: has } = useLoad(() => api.get<Choice>(`/api/apps/${d.key}/datasets/fields/${x.process}`).catch(() => ({ fields: [], tables: [] }) as Choice), [d.key, x.process, d.rev]);
  const tables = has?.tables.map((y) => ({ value: y.key, label: y.label })) ?? [], all = columnsOf(has, x.table);
  const roles = (c.roles ?? []).map((r) => ({ value: r.key, label: tx(r.name) || r.key }));
  const live = (d.liveNow as { datasets?: Dataset[] } | undefined)?.datasets?.some((y) => y.key === x.key);
  const label = (i: number, l: string) => put({ columns: x.columns.map((y, n) => (n === i ? { ...y, label: l } : y)) });
  const swap = (i: number) => { const n = x.columns.slice(); [n[i - 1], n[i]] = [n[i], n[i - 1]]; put({ columns: n }); };
  return <>{dialog}
    <section className="card">
      <div className="ds-h"><button className="link" onClick={onBack}>← {t("All data sets")}</button>{!readOnly && <button className="link danger" onClick={onDelete}>{t("Delete the data set")}</button>}</div>
      <div className="row2"><Field label={t("Name")}><input disabled={readOnly} value={x.name} onChange={(y) => put({ name: y.target.value })} /></Field>
        <Field label={t("Short name in the address (English letters)")}><KeyInput value={x.key} off={readOnly || !!live} taken={sets.filter((y) => y !== x).map((y) => y.key)} onChange={(key) => put({ key })} /></Field></div>
      {live && <p className="small muted">{t("The short name stays while the app people use has this data set: reports are connected to it.")}</p>}
      <div className="row2"><Field label={t("Case type")}><Dropdown disabled={readOnly} options={(c.parts ?? []).map((p) => ({ value: p.process, label: nameOf(p.process) }))} value={x.process} onChange={(process) => process && process !== x.process && put({ process, table: undefined, where: undefined, columns: x.columns.filter((y) => BASE.some(([k]) => k === y.field)) })} /></Field>
        <Field label={t("One row for each")}><Dropdown disabled={readOnly || (!tables.length && !x.table)} options={[{ value: "case", label: t("Case") }, ...tables.map((y) => ({ value: y.value, label: `${t("Row of")} ${y.label}` }))]} value={x.table || "case"} onChange={(v) => put({ table: !v || v === "case" ? undefined : v, columns: x.columns.filter((y) => !y.field.startsWith("row.")) })} /></Field></div>
      <Field label={t("Columns")}><Dropdown multiple disabled={readOnly} options={all} value={x.columns.map((y) => y.field)} onChange={(v: string[]) => put({ columns: withColumns(x.columns, v, all) })} /></Field>
      <ol className="ds-cols">{x.columns.map((y, i) => <li key={y.field}><input aria-label={`${t("Heading of the column")} ${i + 1}`} disabled={readOnly} value={y.label} onChange={(v) => label(i, v.target.value)} />
        {!readOnly && <><button className="link small" disabled={!i} onClick={() => swap(i)}>{t("Up")}</button><button className="link small danger" onClick={() => put({ columns: x.columns.filter((_, n) => n !== i) })}>{t("Remove")}</button></>}</li>)}</ol>
      {live && <p className="small muted">{t("Reports find a column by its heading: a new heading is a new column for them.")}</p>}
      <div className="fb-prop"><span>{t("Only where")}</span><RuleList rules={x.where} fields={dashFields(subjects, x.process, false)} onChange={(where) => put({ where })} /></div>
      <Field label={t("Which systems may read it")}><Dropdown multiple disabled={readOnly} placeholder="Every system of this app" options={roles} value={x.roles ?? []} onChange={(v: string[]) => put({ roles: v.length ? v : undefined })} /></Field>
    </section>
    <Preview app={d.key} x={x} />
    <Connect app={d.key} x={x} live={!!live} />
    <OpenEdit app={d.key} x={x} off={readOnly} put={put} />
  </>;
}

/** The short name is stored when it is complete and free. */
function KeyInput({ value, off, taken, onChange }: { value: string; off: boolean; taken: string[]; onChange: (v: string) => void }) {
  const [v, setV] = useState(value);
  const ok = /^[A-Za-z][A-Za-z0-9_]{1,39}$/.test(v) && !taken.some((x) => x.toLowerCase() === v.toLowerCase());
  return <><input className="mono" disabled={off} value={v} aria-invalid={!ok} onChange={(x) => setV(x.target.value)} onBlur={() => { if (ok && v !== value) onChange(v); }} />{!ok && <span className="err-t">{t("2 to 40 English letters, digits or _, not used yet")}</span>}</>;
}

function Preview({ app, x }: { app: string; x: Dataset }) {
  const [r, setR] = useState<{ data: Rows; total: number }>();
  const [e, setE] = useState<string>();
  const what = JSON.stringify({ ...x, open: undefined });
  useEffect(() => { let dead = false; const id = setTimeout(() => api.post<{ data: Rows; total: number }>(`/api/apps/${app}/datasets/preview`, JSON.parse(what)).then((y) => { if (!dead) { setR(y); setE(undefined); } }).catch((y) => !dead && setE(y.message)), 600); return () => { dead = true; clearTimeout(id); }; }, [app, what]);
  return <section className="card"><h3>{t("Preview")}</h3><p className="small muted">{t("The first 20 rows, as you may see them. A system sees them with its own rights.")}</p><Err e={e} />
    {r && (r.data.rows.length ? <><DataRowsTable d={{ ...r.data, cols: r.data.cols.slice(1), rows: r.data.rows.map((y) => y.slice(1)) }} /><p className="small muted">{r.total} {t("rows")}{r.data.note && `, ${t(r.data.note)}`}</p></> : <div className="wq-empty">{t("No case fits. Open one in the app, or change the conditions.")}</div>)}
  </section>;
}

const Copy = ({ text }: { text: string }) => { const [ok, setOk] = useState(false); return <div className="ds-a"><code>{text}</code><button className="btn-s" onClick={() => navigator.clipboard?.writeText(text).then(() => setOk(true)).catch(() => {})}>{t(ok ? "Copied" : "Copy")}</button></div>; };

function Connect({ app, x, live }: { app: string; x: Dataset; live: boolean }) {
  const root = `${typeof location === "undefined" ? "" : location.origin}${tenant() ? `/${tenant()}` : ""}/api`;
  const { data: reads } = useLoad(() => api.get<{ at: string; who: string; how: string; rows: number }[]>(`/api/apps/${app}/dataset-reads/${x.key}`).catch(() => []), [app, x.key]);
  return <section className="card"><h3>{t("Connect")}</h3>
    {!live && <p className="warn">{t("The address works once the app is published with this data set.")}</p>}
    <p>{t("Address for Power BI and Excel (OData)")}</p><Copy text={`${root}/odata/`} />
    <p>{t("Whole table as a file, for other programs")}</p><Copy text={`${root}/data/${x.key}.csv`} /><Copy text={`${root}/data/${x.key}.json`} />
    <details open><summary>{t("First: a system with a secret")}</summary><ol className="ac-steps"><li>{t("Open the tab “Who uses it” and press “Add a system”. Give it a name, for example Power BI, and a role that may see the cases.")}</li><li>{t("Copy the secret. It is shown only once and is used as the password.")}</li></ol></details>
    <details><summary>Power BI Desktop</summary><ol className="ac-steps"><li>{t("Press Get data, then OData feed.")}</li><li>{t("Put in the address above and press OK.")}</li><li>{t("Choose Basic at the left. User name: any word. Password: the secret. Press Connect.")}</li><li>{t("Tick the data set")} <b>{x.key}</b> {t("and press Load. To get new data press Refresh.")}</li></ol></details>
    <details><summary>Excel</summary><ol className="ac-steps"><li>{t("On the Data tab press Get Data, From Other Sources, From OData Feed.")}</li><li>{t("Put in the address above and press OK.")}</li><li>{t("Choose Basic. User name: any word. Password: the secret. Press Connect.")}</li><li>{t("Choose the data set")} <b>{x.key}</b> {t("and press Load. To get new data press Refresh All.")}</li></ol></details>
    <h4 className="mt">{t("Who read it")}</h4>
    {reads?.length ? <div className="tbl-wrap"><table className="tbl"><tbody>{reads.slice(0, 10).map((r, i) => <tr key={i}><td className="nw">{dt(r.at)}</td><td>{r.who}</td><td>{r.how}</td><td className="num">{r.rows} {t("rows")}</td></tr>)}</tbody></table></div> : <p className="small muted">{t("Nobody has read it yet. Reading is written down once an hour for each system.")}</p>}
  </section>;
}

function OpenEdit({ app, x, off, put }: { app: string; x: Dataset; off: boolean; put: (p: Partial<Dataset>) => void }) {
  const o = x.open, [r, setR] = useState<OpenTable>(), [e, setE] = useState<string>();
  const set = (p: Partial<Open>) => put({ open: { ...o!, ...p } });
  const what = o?.columns.length ? JSON.stringify(x) : "";
  useEffect(() => { if (!what) { setR(undefined); return; } let dead = false; const id = setTimeout(() => api.post<OpenTable>(`/api/apps/${app}/datasets/preview?open=1`, JSON.parse(what)).then((y) => { if (!dead) { setR(y); setE(undefined); } }).catch((y) => { if (!dead) { setE(y.message); setR(undefined); } }), 600); return () => { dead = true; clearTimeout(id); }; }, [app, what]);
  return <section className="card"><h3>{t("Open data")}</h3>
    <Toggle disabled={off} label={t("Also give it to everybody on the public pages")} on={!!o} set={(v) => put({ open: v ? { title: x.name, about: x.about ?? "", licence: "dga", columns: [], least: 5 } : undefined })} />
    {o && <><p className="small muted">{t("It goes out after the app is published and a second person approved it in the list of data sets. Every change needs approval again.")}</p>
      {(["th", "en"] as const).map((l) => <div key={l} className="row2"><Field label={`${t("Title")} (${l === "th" ? "ไทย" : "English"})`}><input disabled={off} value={part(o.title, l)} onChange={(y) => set({ title: withPart(o.title, l, y.target.value) })} /></Field>
        <Field label={`${t("Description")} (${l === "th" ? "ไทย" : "English"})`}><input disabled={off} value={part(o.about, l)} onChange={(y) => set({ about: withPart(o.about, l, y.target.value) })} /></Field></div>)}
      <div className="row2"><Field label={t("Licence")}><Dropdown disabled={off} options={LICENCES.map((y) => ({ value: y.value, label: t(y.label) }))} value={o.licence} onChange={(v) => v && set({ licence: v })} /></Field>
        <Field label={t("Hide groups with fewer cases than")}><input type="number" min={1} max={1000} disabled={off} value={o.least} onChange={(y) => set({ least: Math.max(1, Math.min(1000, Math.round(Number(y.target.value)) || 1)) })} /></Field></div>
      <Field label={t("Columns everybody sees")}><Dropdown multiple disabled={off} options={x.columns.filter((y) => y.field !== "title" && y.field !== "createdBy").map((y) => ({ value: y.field, label: y.label }))} value={o.columns} onChange={(columns: string[]) => set({ columns })} /></Field>
      <p className="small muted">{t("Rows with the same words count as one group; numbers are added up. Personal, hidden and masked data cannot be chosen.")}</p>
      <Err e={e} />{r && <><h4>{t("What everybody will see")}</h4>{r.rows.length ? <DataRowsTable d={r} /> : <div className="wq-empty">{t("Every group is too small to be shown. Choose fewer columns.")}</div>}{r.hidden && <p className="small muted">{t("Small groups are left out.")}</p>}</>}</>}
  </section>;
}
