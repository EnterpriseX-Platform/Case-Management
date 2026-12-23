// What this system keeps: loans of equipment, in the memory of the page.
import type { Field, Form } from "@lowcode/core/types";
import type { Dash, Result } from "@lowcode/dashboards/model";
import type { Query } from "@lowcode/dashboards/query";
import type { Subject } from "@lowcode/ui/RuleList";
import type { Answer } from "@lowcode/tables/caselist";

export type Loan = { id: string; no: string; stage: "asked" | "lent" | "back"; day: string; values: Record<string, any> };
export const STAGES = [{ value: "asked", label: "ขอยืม" }, { value: "lent", label: "ยืมอยู่" }, { value: "back", label: "คืนแล้ว" }];
const KINDS = [{ value: "camera", label: "กล้องถ่ายภาพ" }, { value: "laptop", label: "คอมพิวเตอร์พกพา" }, { value: "projector", label: "เครื่องฉายภาพ" }];

const fields: Field[] = [
  { key: "h1", label: "การยืม", type: "section", width: 12 } as Field,
  { key: "who", label: "ผู้ยืม", type: "text", required: true, width: 6 },
  { key: "kind", label: "ประเภทครุภัณฑ์", type: "select", options: KINDS, required: true, width: 6 },
  { key: "until", label: "ยืมถึงวันที่", type: "date", required: true, width: 6 },
  { key: "outside", label: "นำออกนอกสถานที่", type: "checkbox", width: 6 },
  { key: "where", label: "สถานที่ที่นำไปใช้", type: "text", required: true, width: 12, show: { rules: [{ field: "outside", op: "eq", value: "true" }] } as Field["show"] },
  { key: "h2", label: "รายการที่ยืม", type: "section", width: 12 } as Field,
  { key: "items", label: "", type: "table", width: 12, columns: [
    { key: "name", label: "รายการ", type: "text", required: true }, { key: "qty", label: "จำนวน", type: "number", min: 1 }, { key: "price", label: "ราคาต่อหน่วย", type: "money" },
    { key: "sum", label: "มูลค่า", type: "money", calc: "qty * price", total: true } as Field] },
];
export const form = { now: { key: "loan", name: "ขอยืมครุภัณฑ์", version: 1, schema: { fields } } as Form };

const ago = (n: number) => new Date(Date.now() - n * 864e5).toISOString();
export const loans: Loan[] = Array.from({ length: 24 }, (_, i) => ({
  id: String(i + 1), no: `ย.${String(i + 1).padStart(3, "0")}`, stage: STAGES[i % 3].value as Loan["stage"], day: ago((i * i) % 29),
  values: { who: ["กองคลัง", "กองช่าง", "ฝ่ายประชาสัมพันธ์"][i % 3], kind: KINDS[[0, 1, 1, 2, 1, 0, 1, 1][i % 8]].value, until: ago(i - 9).slice(0, 10), value: 4000 + ((i * 3700) % 41000) },
}));

export const subjects: Subject[] = [{ key: "loan", name: "การยืม", stages: STAGES, fields: [
  { key: "kind", label: "ประเภทครุภัณฑ์", type: "select", options: KINDS }, { key: "who", label: "ผู้ยืม", type: "text" }, { key: "value", label: "มูลค่า", type: "money" }] }] as Subject[];

export const board: Dash = { name: "ภาพรวมการยืม", days: 30, widgets: [
  { id: "a", type: "figures", title: "ยอดรวม", w: 12, measures: [{ label: "จำนวนครั้ง", agg: "count" }, { label: "มูลค่ารวม", agg: "sum", field: "data.value" }] },
  { id: "b", type: "chart", chart: "bars", title: "ตามประเภทครุภัณฑ์", w: 6, groupBy: "data.kind", measures: [{ label: "จำนวนครั้ง", agg: "count" }] },
  { id: "c", type: "chart", chart: "lines", title: "ตามวัน", w: 6, groupBy: "created.day", measures: [{ label: "จำนวนครั้ง", agg: "count" }] }],
  filters: [{ field: "data.kind" }] } as Dash;

const of = (l: Loan, field?: string) => !field ? "" : field === "stage" ? l.stage : field.startsWith("created") ? l.day.slice(0, 10) : l.values[field.replace(/^data\./, "")];
/** The figures of a panel. Another system would ask its own server here. */
export const query: Query = async (w, f): Promise<Result> => {
  const after = Date.now() - f.days * 864e5;
  const there = loans.filter((l) => +new Date(l.day) >= after && [...(f.where ?? []), ...(w.where ?? [])].every((r) => { const v = String(of(l, r.field) ?? ""), xs = (r.value ?? "").split(","); return r.op === "!=" || r.op === "notin" ? !xs.includes(v) : xs.includes(v); }));
  const measures = w.measures?.length ? w.measures : [{ label: "จำนวน", agg: "count" }];
  const work = (ls: Loan[]) => measures.map((m) => { const xs = ls.map((l) => Number(of(l, m.field) ?? 0)); const sum = xs.reduce((a, b) => a + b, 0); return m.agg === "count" ? ls.length : m.agg === "avg" ? (ls.length ? sum / ls.length : 0) : sum; });
  if (w.type === "cases") return { columns: ["เลขที่", "ผู้ยืม"], rows: there.map((l) => [l.no, l.values.who]), total: there.length };
  if (w.type === "figures" || !w.groupBy) { const got = work(there); return { columns: ["", "ค่า"], rows: measures.map((m, i) => [m.label ?? "", got[i]]), total: there.length }; }
  const groups = new Map<string, Loan[]>();
  for (const l of there) { const k = String(of(l, w.groupBy) ?? ""), name = w.groupBy.startsWith("created") ? k : [...STAGES, ...KINDS].find((o) => o.value === k)?.label ?? k; groups.set(name, [...(groups.get(name) ?? []), l]); }
  return { columns: ["", ...measures.map((m) => m.label ?? "")], rows: [...groups].sort(([a], [b]) => a.localeCompare(b, "th")).map(([k, ls]) => [k, ...work(ls)]), total: there.length };
};

const day = (s: string) => new Date(s).toLocaleDateString("th-TH", { day: "numeric", month: "short", year: "2-digit" });
export const late = (l: Loan) => l.stage === "lent" && l.values.until < new Date().toISOString().slice(0, 10);
/** The loans at a stage ("late": not brought back in time) whose words fit, as the list draws them. */
export const list = (stage = "", words = ""): Answer => {
  const w = words.trim().toLowerCase(), kind = (l: Loan) => KINDS.find((k) => k.value === l.values.kind)?.label ?? "";
  const there = loans.filter((l) => (!stage || (stage === "late" ? late(l) : l.stage === stage)) && (!w || `${l.no} ${l.values.who} ${kind(l)}`.toLowerCase().includes(w)));
  const first = (l: Loan) => (late(l) ? 0 : l.stage === "asked" ? 1 : l.stage === "lent" ? 2 : 3); // what someone has to act on
  there.sort((x, y) => first(x) - first(y) || String(x.values.until).localeCompare(String(y.values.until)));
  return {
    view: { name: "การยืมทั้งหมด", columns: ["number", "title", "kind", "until", "stage", "data.value"] }, page: 1, size: 50, total: there.length,
    columns: [{ key: "number", label: "Case no.", type: "text" }, { key: "title", label: "Title", type: "text" }, { key: "kind", label: "ประเภทครุภัณฑ์", type: "text" }, { key: "until", label: "กำหนดคืน", type: "text" },
      { key: "stage", label: "Stage", type: "text" }, { key: "data.value", label: "มูลค่า (บาท)", type: "money", total: true }],
    sums: { "data.value": there.reduce((a, l) => a + (l.values.value ?? 0), 0) },
    rows: there.map((l) => ({ id: l.id, number: l.no, title: l.values.who, status: l.stage === "back" ? "completed" : "running", tones: { stage: late(l) ? "6" : l.stage === "lent" ? "4" : l.stage === "asked" ? "1" : "3" },
      cells: [l.no, l.values.who, kind(l), l.values.until ? day(l.values.until) : "", late(l) ? "เกินกำหนดคืน" : STAGES.find((s) => s.value === l.stage)?.label, l.values.value ?? null] })),
  };
};

const box = (id: string, x: number, w = 100, h = 80, y = 80) => `<bpmndi:BPMNShape id="${id}_s" bpmnElement="${id}"><dc:Bounds x="${x}" y="${y}" width="${w}" height="${h}"/></bpmndi:BPMNShape>`;
const line = (id: string, a: number, b: number) => `<bpmndi:BPMNEdge id="${id}_e" bpmnElement="${id}"><di:waypoint x="${a}" y="120"/><di:waypoint x="${b}" y="120"/></bpmndi:BPMNEdge>`;
export const way = `<?xml version="1.0" encoding="UTF-8"?>
<bpmn:definitions xmlns:bpmn="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:bpmndi="http://www.omg.org/spec/BPMN/20100524/DI" xmlns:dc="http://www.omg.org/spec/DD/20100524/DC" xmlns:di="http://www.omg.org/spec/DD/20100524/DI" id="d" targetNamespace="loan">
<bpmn:process id="loan" isExecutable="true"><bpmn:startEvent id="s" name="ขอยืม"><bpmn:outgoing>f1</bpmn:outgoing></bpmn:startEvent><bpmn:userTask id="ok" name="อนุมัติการยืม"><bpmn:incoming>f1</bpmn:incoming><bpmn:outgoing>f2</bpmn:outgoing></bpmn:userTask><bpmn:userTask id="give" name="จ่ายครุภัณฑ์"><bpmn:incoming>f2</bpmn:incoming><bpmn:outgoing>f3</bpmn:outgoing></bpmn:userTask><bpmn:userTask id="back" name="ตรวจรับคืน"><bpmn:incoming>f3</bpmn:incoming><bpmn:outgoing>f4</bpmn:outgoing></bpmn:userTask><bpmn:endEvent id="e" name="เสร็จสิ้น"><bpmn:incoming>f4</bpmn:incoming></bpmn:endEvent>
<bpmn:sequenceFlow id="f1" sourceRef="s" targetRef="ok"/><bpmn:sequenceFlow id="f2" sourceRef="ok" targetRef="give"/><bpmn:sequenceFlow id="f3" sourceRef="give" targetRef="back"/><bpmn:sequenceFlow id="f4" sourceRef="back" targetRef="e"/></bpmn:process>
<bpmndi:BPMNDiagram id="dg"><bpmndi:BPMNPlane id="pl" bpmnElement="loan">${box("s", 40, 36, 36, 102)}${box("ok", 140)}${box("give", 300)}${box("back", 460)}${box("e", 620, 36, 36, 102)}${line("f1", 76, 140)}${line("f2", 240, 300)}${line("f3", 400, 460)}${line("f4", 560, 620)}</bpmndi:BPMNPlane></bpmndi:BPMNDiagram></bpmn:definitions>`;
