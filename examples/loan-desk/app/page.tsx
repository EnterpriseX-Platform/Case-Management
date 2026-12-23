"use client";
import { useEffect, useState } from "react";
import { configure } from "@lowcode/core/host";
import { addWords, setLanguage } from "@lowcode/core/i18n";
import type { Dash } from "@lowcode/dashboards/model";
import Dashboard from "@lowcode/dashboards/Dashboard";
import { FlowDiagram } from "@lowcode/flow/FlowDiagram";
import FormBuilder from "@lowcode/forms/FormBuilder";
import FormRenderer, { validate } from "@lowcode/forms/FormRenderer";
import { applyTheme, effective } from "@lowcode/look/theme";
import CaseTable from "@lowcode/tables/CaseTable";
import dashWords from "@lowcode/dashboards/th";
import flowWords from "@lowcode/flow/th";
import formWords from "@lowcode/forms/th";
import tableWords from "@lowcode/tables/th";
import { board, form, late, list, loans, query, STAGES, subjects, way } from "./data";

// the one place where this system tells the parts what it has
addWords({ ...formWords, ...dashWords, ...tableWords, ...flowWords, "Case no.": "เลขที่ใบยืม", "Title": "ผู้ยืม", "Stage": "สถานะ", "Cases": "การยืม" });
setLanguage("th");
configure({ "dashboards:query": query, href: () => undefined });

const LOOK = effective({}, { accent: "#005d5d", header: "#ffffff", font: "Prompt", radius: 8, design: { ground: "#f4f4f4", surface: "#ffffff", ink: "#161616", charts: ["#007d79", "#0f62fe", "#8a3ffc", "#ba4e00"] } });

const TABS = { ask: "ขอยืม", all: "รายการยืม", board: "ภาพรวม", way: "ขั้นตอน", build: "แก้แบบฟอร์ม" };
type Tab = keyof typeof TABS;
export default function Desk() {
  const [tab, setTab] = useState<Tab>("all"), [dash, setDash] = useState<Dash>(board);
  useEffect(() => applyTheme(LOOK), []);
  return <>
    <header className="desk-head"><strong>ระบบยืมครุภัณฑ์</strong><nav aria-label="เมนูหลัก">{(Object.keys(TABS) as Tab[]).map((k) => <button key={k} aria-current={k === tab ? "page" : undefined} onClick={() => setTab(k)}>{TABS[k]}</button>)}</nav></header>
    <main className={"main " + (tab === "build" ? "desk-tool" : "desk-main")}>
      {tab === "ask" && <Ask onList={() => setTab("all")} />}
      {tab === "all" && <All onAsk={() => setTab("ask")} />}
      {tab === "board" && <Dashboard value={dash} subjects={subjects} onSave={async (d) => { setDash(d); return d; }} />}
      {tab === "way" && <><Head title="ขั้นตอนการยืม" about="ตัวอย่างใบยืมที่อนุมัติแล้วและกำลังรอจ่ายครุภัณฑ์" /><div className="desk-card"><FlowDiagram xml={way} done={["s", "ok"]} active={["give"]} /></div></>}
      {tab === "build" && <FormBuilder id="loan" load={async () => form.now} save={async (f) => (form.now = { ...f, version: (f.version ?? 0) + 1 })} />}
    </main>
  </>;
}

const Head = ({ title, about, children }: { title: string; about?: string; children?: React.ReactNode }) =>
  <div className="desk-title"><div><h1>{title}</h1>{about && <p>{about}</p>}</div>{children}</div>;

/** What is on loan: what is late comes first to the eye. */
function All({ onAsk }: { onAsk: () => void }) {
  const [stage, setStage] = useState(""), [words, setWords] = useState("");
  const n = (s: string) => loans.filter((l) => !s || (s === "late" ? late(l) : l.stage === s)).length, a = list(stage, words);
  return <>
    <Head title="รายการยืม"><button className="btn" onClick={onAsk}>ขอยืมครุภัณฑ์</button></Head>
    <div className="desk-card desk-list">
      <div className="desk-bar">
        <div className="desk-pick" role="group" aria-label="สถานะ">{[{ value: "", label: "ทั้งหมด" }, ...STAGES, { value: "late", label: "เกินกำหนดคืน" }].map((s) =>
          <button key={s.value} aria-pressed={stage === s.value} className={s.value === "late" && n("late") ? "late" : undefined} onClick={() => setStage(s.value)}>{s.label} <b>{n(s.value)}</b></button>)}</div>
        <input type="search" aria-label="ค้นหา" placeholder="ค้นเลขที่ ผู้ยืม หรือประเภท" value={words} onChange={(e) => setWords(e.target.value)} />
      </div>
      {a.rows.length ? <CaseTable a={a} /> : <p className="desk-none">ไม่พบใบยืมที่ตรงกับที่ค้น</p>}
    </div>
  </>;
}

const START = { items: [{}] };
const baht = (n: number) => n.toLocaleString("th-TH", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
function Ask({ onList }: { onList: () => void }) {
  const { fields, pages } = form.now.schema;
  const [data, setData] = useState<Record<string, any>>(START), [errors, setErrors] = useState<Record<string, string>>({}), [sent, setSent] = useState("");
  const rows: any[] = (data.items ?? []).filter((r: any) => r.name || r.qty || r.price), value = rows.reduce((a, r) => a + (Number(r.qty) || 0) * (Number(r.price) || 0), 0);
  const send = (e: React.FormEvent) => {
    e.preventDefault();
    const bad = validate(fields, data, pages); setErrors(bad);
    if (Object.keys(bad).length) { requestAnimationFrame(() => document.querySelector(".ferr, .bad")?.scrollIntoView({ block: "center" })); return; }
    const no = `ย.${String(loans.length + 1).padStart(3, "0")}`;
    loans.unshift({ id: String(loans.length + 1), no, stage: "asked", day: new Date().toISOString(), values: { ...data, value } });
    setSent(no); setData(START);
  };
  if (sent) return <div className="desk-card desk-sent" role="status"><h1>รับคำขอแล้ว</h1><p>เลขที่ใบยืม <b>{sent}</b> เจ้าหน้าที่จะอนุมัติก่อนจ่ายครุภัณฑ์</p>
    <div><button className="btn" onClick={onList}>ดูรายการยืม</button><button className="btn-o" onClick={() => setSent("")}>ขอยืมอีกใบ</button></div></div>;
  return <form noValidate onSubmit={send}>
    <Head title={form.now.name} about="กรอกว่าใครยืมอะไร ถึงเมื่อใด แล้วส่งให้เจ้าหน้าที่อนุมัติ" />
    <div className="desk-two">
      <div className="desk-card desk-form"><FormRenderer fields={fields} pages={pages} data={data} onChange={setData} errors={errors} /></div>
      <aside className="desk-card desk-sum" aria-label="สรุปคำขอ">
        <h2>สรุปคำขอ</h2>
        <dl><div><dt>จำนวนรายการ</dt><dd>{rows.length}</dd></div><div className="big"><dt>มูลค่ารวม (บาท)</dt><dd>{baht(value)}</dd></div></dl>
        <h2>หลังส่งคำขอ</h2>
        <ol><li>เจ้าหน้าที่อนุมัติ</li><li>รับครุภัณฑ์</li><li>คืนภายในกำหนด</li></ol>
        {Object.keys(errors).length > 0 && <p className="desk-bad" role="alert">ยังกรอกไม่ครบ ดูช่องที่มีข้อความสีแดง</p>}
        <button className="btn" type="submit">ส่งคำขอยืม</button>
      </aside>
    </div></form>;
}
