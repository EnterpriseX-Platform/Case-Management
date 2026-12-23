"use client";
// Pages with made-up content for the designer of a look: a form, a case, a
// list, a dashboard and every part on one page, drawn by what draws the real ones.
import { useEffect, useState } from "react";
import { GroupedBars, Lines, NamedBars, StackBar } from "@lowcode/dashboards/Charts";
import Dropdown from "@lowcode/ui/Dropdown";
import FormRenderer from "@lowcode/forms/FormRenderer";
import { layoutOf } from "@lowcode/forms/arrange";
import { useShown } from "@lowcode/look/theme";
import StageBar from "@/components/StageBar";
import { TaskFacts } from "@/components/TaskForm";
import { Page, Status } from "@/components/ui";
import { api, Field, Form, StageView } from "@/lib/api";
import { useAbout, useApp } from "@/lib/app";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";

type Step = { nodeId: string; name: string; binding?: { formKey?: string } };
const FORM: Field[] = [
  { key: "s1", type: "section", label: "Applicant" }, { key: "name", type: "text", label: "Name", required: true, width: 6 }, { key: "mail", type: "text", label: "E-mail", width: 6, help: "The answer is sent here." },
  { key: "kind", type: "select", label: "Kind of request", width: 6, required: true, options: [{ value: "a", label: "New" }, { value: "b", label: "Go on from last year" }] }, { key: "day", type: "date", label: "Date needed", width: 6 },
  { key: "s2", type: "section", label: "Money", help: "All amounts in baht, with tax." },
  { key: "sum", type: "money", label: "Amount (baht)", width: 6 }, { key: "add", type: "money", label: "Other costs", width: 6 }, { key: "whole", type: "money", label: "Total", width: 6, calc: "sum + add" }, { key: "ok", type: "radio", label: "Ready to start", width: 6, options: [{ value: "y", label: "Yes" }, { value: "n", label: "Not yet" }] },
  { key: "s3", type: "section", label: "Reason" },
  { key: "why", type: "textarea", label: "Reason", width: 12, required: true },
] as unknown as Field[];
const say = (fs: Field[]) => fs.map((f) => ({ ...f, label: t(f.label), help: f.help && t(f.help), options: f.options?.map((o) => ({ ...o, label: t(o.label) })) }));
const ROWS = [["REQ-0128", "Office chairs", "Review", 142000, "running"], ["REQ-0131", "Laser printers", "Approve", 186600, "running"], ["REQ-0119", "Network equipment", "Fill in", 1250000, "running"], ["REQ-0102", "Training on data", "Finished", 480000, "completed"], ["REQ-0097", "Cloud service", "Finished", 960000, "completed"], ["REQ-0088", "Meeting room", "Stopped", 75000, "cancelled"]] as const;
const DAY = "2026-11-26T09:30:00Z";
const STAGES = [["Fill in", "done"], ["Review", "done"], ["Approve", "current"], ["Follow up", "upcoming"]].map(([n, s], i) => ({ key: String(i), name: n, state: s, kind: "primary", entered: s === "done" || s === "current" ? DAY : undefined })) as unknown as StageView[];
const money = (n: number) => n.toLocaleString();

export default function Sample() {
  const [q, setQ] = useState<URLSearchParams>();
  useEffect(() => setQ(new URLSearchParams(location.search)), []);
  const { app } = useApp();
  const v = q?.get("v") ?? "", s = q?.get("s") ?? "parts";
  const { data: of } = useLoad(() => (v ? api.get<{ processKey?: string }>(`/api/versions/${v}`).catch(() => null) : Promise.resolve(null)), [v]);
  useAbout(of?.processKey);
  if (!q || !app) return null;
  if (s === "form") return <FormSample v={v} />;
  if (s === "case") return <CaseSample />;
  if (s === "list") return <Page title={t("My work")} actions={<button className="btn">{t("Get next work")}</button>}><Tools /><List /></Page>;
  if (s === "board") return <Page title={t("Overview")}><Board /></Page>;
  return <Parts />;
}

/** The first form of the micro app itself; a made-up one until it has a form. */
function FormSample({ v }: { v: string }) {
  const { data: form } = useLoad(async () => {
    const steps = v ? await api.get<Step[]>(`/api/versions/${v}/steps`).catch(() => [] as Step[]) : [], k = steps?.find((x) => x.binding?.formKey);
    const f = k && await api.get<Form>(`/api/forms/${encodeURIComponent(k.binding!.formKey!)}`).catch(() => null);
    return { title: f && k ? k.name : t("Budget request"), fields: f ? f.schema.fields : say(FORM), pages: f ? f.schema.pages : undefined, layout: f?.schema.layout };
  }, [v]);
  const [data, setData] = useState<Record<string, unknown>>({});
  const layout = layoutOf(form?.layout, useShown().design?.form);
  if (!form) return null;
  return <Page kind="task" title={form.title} crumb={{ href: "/work", label: t("My work") }}>
    <TaskFacts title={t("Office chairs")} fields={[{ key: "no", label: t("Case no."), summary: true, type: "text" }, { key: "sum", label: t("Amount (baht)"), summary: true, type: "money" }] as never} vars={{ no: "REQ-0128", sum: 142000 }} />
    <div className="card task"><div className="tf"><div className="tf-main"><FormRenderer fields={form.fields} pages={form.pages} layout={layout} data={data} onChange={setData} /></div></div>
      <div className="tf-bar"><div className="tf-row"><div className="tf-state small">{t("Saved")} 09:30</div><button type="button" className="btn-o">{t("Send back")}</button><button type="button" className="btn">{t("Submit")}</button></div></div></div>
  </Page>;
}

function CaseSample() {
  return <Page title={`REQ-0128, ${t("Office chairs")}`} actions={<><Status s="running" /><button className="btn-o">{t("Send back")}</button><button className="btn">{t("Approve")}</button></>}>
    <StageBar stages={STAGES.map((x) => ({ ...x, name: t(x.name) }))} />
    <div className="case-head">{[["Amount (baht)", money(142000)], ["Organisation", t("Office of the Secretary")], ["Initiator", t("Somsri K.")], ["Budget year", "2571"]].map(([a, b]) => <div key={a} className="kv1"><span>{t(a)}</span><span>{b}</span></div>)}</div>
    <div className="tabs">{["Timeline", "Data", "Files", "Related"].map((x, i) => <button key={x} className={i ? "" : "on"}>{t(x)}</button>)}</div>
    <div className="cols"><div><List n={3} /></div><div><div className="card"><h3>{t("Details")}</h3><dl className="kv"><dt>{t("Status")}</dt><dd><Status s="running" /></dd><dt>{t("Due")}</dt><dd>30/11/2026</dd><dt>{t("Files")}</dt><dd><a href="#main">spec.pdf</a></dd></dl></div></div></div>
  </Page>;
}

const Tools = () => { const [v, setV] = useState("a"); return <div className="wq-tools"><input className="wq-search" type="search" placeholder={t("Search cases")} aria-label={t("Search cases")} /><div className="wq-pick"><Dropdown value={v} options={[{ value: "a", label: t("All") }, { value: "b", label: t("Overdue") }]} onChange={setV} /></div><span className="wq-chip">{t("Budget year")} 2571 <button type="button" aria-label={t("Remove")}>×</button></span></div>; };
const List = ({ n = 6 }: { n?: number }) => <div className="tbl-wrap"><table className="tbl"><thead><tr><th>{t("Case no.")}</th><th>{t("Title")}</th><th>{t("Step")}</th><th className="r">{t("Amount (baht)")}</th><th>{t("Status")}</th></tr></thead>
  <tbody>{ROWS.slice(0, n).map(([no, name, step, sum, st]) => <tr key={no}><td className="nw"><a href="#main">{no}</a></td><td>{t(name)}</td><td>{t(step)}</td><td className="r">{money(sum)}</td><td><Status s={st} /></td></tr>)}</tbody></table></div>;

function Board() {
  const c = (i: number) => `var(--series-${i})`, q = ["Q1", "Q2", "Q3", "Q4"];
  const two = [{ key: "a", label: t("Asked"), color: c(1) }, { key: "b", label: t("Approved"), color: c(2) }], data = q.map((x, i) => ({ x, values: { a: [32, 41, 28, 36][i], b: [21, 30, 24, 29][i] } }));
  const box = (w: number, title: string, x: React.ReactNode) => <section className="db-w" style={{ gridColumn: `span ${w}` }}><h4><span>{t(title)}</span></h4>{x}</section>;
  return <div className="db-grid look-grid">
    {box(24, "Figures", <div className="kf still kf-first">{[["Requests", "137", 82], ["Asked (million baht)", "1,284.5", 64], ["Approved", "104", 76], ["On time", "91%", 91]].map(([a, b, p]) => <div key={a} className="kf-i"><button type="button"><span>{t(String(a))}</span><b>{b}</b><i className="kf-g"><u style={{ width: `${p}%` }} /></i><small><b>{p}%</b> {t("of the aim")}</small></button></div>)}</div>)}
    {box(12, "By quarter", <GroupedBars data={data} series={two} xLabel={(x) => x} height={200} />)}{box(12, "Over time", <Lines data={data} series={two} xLabel={(x) => x} height={200} />)}
    {box(12, "By organisation", <NamedBars data={["Finance", "Health", "Education", "Transport"].map((x, i) => ({ x: t(x), values: { a: [48, 37, 29, 18][i] } }))} series={[{ key: "a", label: t("Requests"), color: c(1) }]} xLabel={(x) => x} />)}
    {box(12, "By kind", <StackBar parts={["New", "Go on from last year", "Joint", "Urgent", "Other"].map((x, i) => ({ key: x, label: t(x), value: [44, 36, 22, 14, 9][i], color: c(i + 1) }))} />)}
  </div>;
}

function Parts() {
  const [d, setD] = useState<Record<string, unknown>>({ name: t("Somsri K."), ok: "y" });
  return <Page title={t("Every part")} actions={<><button className="btn-s">{t("Details")}</button><button className="btn-o">{t("Send back")}</button><button className="btn">{t("Approve")}</button></>}>
    <div className="ok">{t("Saved")}</div><div className="warn">{t("Two fields are still empty")}</div><div className="err">{t("The amount is above the limit")}</div>
    <div className="cols"><div className="card"><h3>{t("A form")}</h3><FormRenderer fields={say(FORM)} data={d} onChange={setD} errors={{ why: t("Fill this in") }} /><div className="bar"><button className="btn">{t("Submit")}</button><button className="btn-o">{t("Save draft")}</button><button className="btn" disabled>{t("Not yet")}</button></div></div>
      <div><div className="card"><h3>{t("Buttons")}</h3><div className="bar"><button className="btn-s danger">{t("Remove")}</button><button className="link">{t("A link")}</button></div><div className="bar"><div className="fb-seg"><button className="on">{t("Day")}</button><button>{t("Month")}</button><button>{t("Year")}</button></div></div></div>
        <div className="tiles mt"><a className="tile" href="#main"><b>{t("Budget request")}</b></a><a className="tile" href="#main"><b>{t("Follow up")}</b></a></div></div></div>
    <div className="mt"><Tools /><List n={3} /></div><div className="mt"><Board /></div>
  </Page>;
}
