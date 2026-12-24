import assert from "node:assert/strict";
import test from "node:test";
// @ts-ignore: comes with bpmn-js, without types
import { BpmnModdle } from "bpmn-moddle";
import { nextWhen, whenFilled } from "../packages/core/src/cond.ts";
import { amountFields, fieldFromData, peopleFields, pickFields, rowFields } from "../packages/core/src/datafields.ts";
import { durParts, makeDur } from "../packages/core/src/duration.ts";
import { evaluate } from "../packages/core/src/expr.ts";
import { approvedKey, decides, DIAGRAM, tidyFlow } from "../packages/flow/src/flowxml.ts";
import { movePage } from "../packages/forms/src/formpages.ts";
import { computeForm } from "../packages/forms/src/formcalc.ts";
import { problemsOf, problemText, stepOf, whyText } from "../packages/core/src/problems.ts";
import { readiness } from "../src/lib/readiness.ts";
import { begin, change, LIMIT, redo, undo } from "../packages/core/src/useHistory.ts";
import type { DataFieldDef, Lifecycle, LCStep, Schema, Step } from "../src/lib/api.ts";

const costs: DataFieldDef = { key: "costs", label: "Costs", type: "list", columns: [{ key: "name", label: "Name", type: "longtext" }, { key: "sum", label: "Sum", type: "money", total: true, min: 0 }, { key: "who", label: "Who", type: "user" }] };
const total: DataFieldDef = { key: "total", label: "Total", type: "money", calc: "sum(costs ?? [], (.sum ?? 0))", required: true };
const model = { data: [costs, total, { key: "tags", label: "Tags", type: "list" }, { key: "boss", label: "Boss", type: "user" }] };

test("a table of the case data offers its totals without any form", () => {
  assert.deepEqual(pickFields(model).map((x) => x.value), ["count:costs", "sum:costs.sum", "total", "tags", "boss"]);
  const form = { key: "f", name: "F", schema: { fields: [{ key: "costs", label: "x", type: "table", columns: [{ key: "vat", label: "VAT", type: "number" }] }] } };
  assert.ok(pickFields(model, [form]).some((x) => x.value === "sum:costs.vat"), "columns only the form has count too");
});

test("a form field made from case data keeps what was set there", () => {
  const f = fieldFromData(costs);
  assert.equal(f.type, "table");
  assert.deepEqual(f.columns!.map((c) => [c.type, c.total, c.min]), [["textarea", undefined, undefined], ["money", true, 0], ["user", undefined, undefined]]);
  const sum = fieldFromData(total);
  assert.equal(sum.type, "money");
  assert.equal(sum.required, undefined);
  assert.equal(computeForm([f, sum], { costs: [{ sum: 2 }, { sum: 3 }] }).total, 5); // moves while filling in
});

test("who decides, which amount and which rows are offered", () => {
  assert.deepEqual(peopleFields(model).map((x) => x.value), ["costs", "boss"]);
  assert.deepEqual(amountFields(model).map((x) => x.value), ["total"]);
  assert.deepEqual(rowFields(model).map((x) => x.value), ["costs", "tags"]);
  assert.deepEqual(rowFields(model, true).map((x) => x.value), ["costs"]);
});

test("a rule between two fields waits until both are filled in", () => {
  const check = '((from ?? "") != "" && (to ?? "") != "" && from <= to)';
  const when = whenFilled(check)!;
  assert.equal(evaluate(when, { from: "2027-01-01" }), false);
  assert.equal(evaluate(when, { from: "2027-01-01", to: "2027-01-02" }), true);
  assert.equal(whenFilled("sum(costs ?? [], (.sum ?? 0)) <= (limit ?? 0)"), '(limit ?? "") != ""');
  assert.equal(whenFilled("(amount ?? 6) > 5"), undefined);
  assert.equal(nextWhen({ check: "" }, check), when);
  assert.equal(nextWhen({ check, when }, "(a ?? 0) > (b ?? 0)"), '(a ?? "") != "" && (b ?? "") != ""');
  assert.equal(nextWhen({ check }, "(a ?? 0) > (b ?? 0)"), undefined, "taken away once: stays away");
  assert.equal(nextWhen({ check, when: "ok == true" }, ""), "ok == true");
});

test("a page moves and its fields stay on it", () => {
  const s: Schema = { pages: [{ key: "a", title: "A" }, { key: "b", title: "B" }], fields: [{ key: "x", label: "X", type: "text" }, { key: "y", label: "Y", type: "text", page: "b" }] };
  const n = movePage(s, "b", -1);
  assert.deepEqual(n.pages!.map((p) => p.key), ["b", "a"]);
  assert.deepEqual(n.fields.map((f) => f.page), ["a", "b"]);
  assert.equal(movePage(s, "a", -1), s);
});

test("undo takes typing back as one step and knows what is stored", () => {
  let h = begin("");
  h = change(h, "a", "label", 1000); h = change(h, "ab", "label", 1200); h = change(h, "x", undefined, 1300);
  assert.equal(h.past.length, 2);
  h = undo(h); assert.equal(h.now, "ab");
  h = undo(h); assert.equal(h.now, ""); assert.equal(h.now, h.saved);
  h = redo(redo(h)); assert.equal(h.now, "x"); assert.equal(redo(h), h);
  for (let i = 0; i < 80; i++) h = change(h, `n${i}`);
  assert.equal(h.past.length, LIMIT);
});

test("every problem is told in words", () => {
  assert.equal(problemText({ level: "error", code: "role-empty", node: "a", step: "Sign", args: { role: "head" } }), "Sign: nobody has the role “head” yet");
  assert.equal(problemText({ level: "error", code: "flow", args: { why: "bpmn: process p has no start event" } }), "The flow has no start");
  assert.equal(problemText({ level: "error", code: "panel", step: "Vote", args: { why: "level 2 has nobody responsible" } }), "Vote: level 2 has nobody responsible");
  assert.equal(problemText({ level: "error", code: "offer", args: { offer: "New", why: "Kind: \"zz\" is not in the list" } }), "The kind of request “New”: Kind: “zz” is not in the list");
  assert.equal(problemText({ level: "error", code: "something-new" }), "Something-new");
  assert.equal(whyText("invalid request: choose who takes part"), "choose who takes part");
  assert.deepEqual(problemsOf(new Error("x")), []);
  assert.equal(problemsOf({ body: { problems: [{ level: "error", code: "nobody" }] } }).length, 1);
});

test("a part of the generated flow leads to its step", () => {
  assert.equal(stepOf("fill_in_when", ["fill-in", "ok"]), "fill-in");
  assert.equal(stepOf("ok", ["fill-in", "ok"]), "ok");
  assert.equal(stepOf("other", ["fill-in"]), undefined);
});

test("a committee is somebody responsible; a level without a role is not", () => {
  const l = (s: Partial<LCStep>): Lifecycle => ({ stages: [{ key: "a", name: "A", kind: "primary", steps: [{ key: "do-it", name: "Do it", kind: "approval", form: "f", ...s }] }] });
  const nobody = (s: Partial<LCStep>, r?: Step[]) => readiness(l(s), r)[1].steps?.map((x) => x.node) ?? [];
  assert.deepEqual(nobody({}), ["do_it"]);
  assert.equal(readiness(l({}), undefined)[1].code, "nobody");
  assert.deepEqual(nobody({ group: { kind: "vote", role: "board" } }), []);
  assert.deepEqual(nobody({ role: "x", group: { kind: "levels", levels: [{ role: "a" }, { role: "" }] } }), ["do_it"]);
  assert.deepEqual(nobody({}, [{ nodeId: "do_it", name: "", type: "", human: true, binding: { nodeId: "do_it", ui: "form", route: { mode: "related", related: "requester" } } }]), []);
});

test("times are a number and a unit", () => {
  assert.deepEqual(durParts("PT90M"), { n: 90, unit: "M" });
  assert.deepEqual(durParts("P2W"), { n: 2, unit: "W" });
  assert.equal(durParts("3 days"), undefined);
  assert.equal(makeDur(4, "H"), "PT4H");
});

test("the line without a condition is written as the default, and an asked step says what it decides", async () => {
  const m = new BpmnModdle({ cm: { name: "cm", uri: "http://enterprisex.io/schema/cm/1.0", prefix: "cm", types: [] } } as never);
  const line = (id: string, a: string, b: string, c = "") => `<sequenceFlow id="${id}" sourceRef="${a}" targetRef="${b}">${c && `<conditionExpression>${c}</conditionExpression>`}</sequenceFlow>`;
  const read = async (yes: string, no = "") => {
    const { rootElement: d } = await m.fromXML(`<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" id="d" targetNamespace="a"><process id="p"><startEvent id="s"><outgoing>f0</outgoing></startEvent>
      <userTask id="u"><incoming>f0</incoming><outgoing>f1</outgoing></userTask><exclusiveGateway id="g"><incoming>f1</incoming><outgoing>f2</outgoing><outgoing>f3</outgoing></exclusiveGateway><endEvent id="e1"><incoming>f2</incoming></endEvent><endEvent id="e2"><incoming>f3</incoming></endEvent>
      ${line("f0", "s", "u")}${line("f1", "u", "g")}${line("f2", "g", "e1", no)}${line("f3", "g", "e2", yes)}</process></definitions>`) as any;
    const nodes = d.rootElements[0].flowElements.filter((x: any) => x.$type !== "bpmn:SequenceFlow");
    return { nodes, xml: async () => (await m.toXML(d)).xml, by: (id: string) => nodes.find((x: any) => x.id === id) };
  };
  const a = await read("${u_approved == false}");
  tidyFlow(a.nodes);
  assert.match(await a.xml(), /<(bpmn:)?exclusiveGateway id="g" default="f2"/);
  assert.match(await a.xml(), /cm:outcome="u_approved"/);
  const b = await read("${amount > 5}", "${amount == 2}");
  b.by("g").default = b.by("g").outgoing[0]; // it got a condition: no longer the way for every other case
  b.by("u").$attrs["cm:outcome"] = "u_approved";
  tidyFlow(b.nodes);
  assert.doesNotMatch(await b.xml(), /default=|outcome=/);
  assert.equal(decides((await read("${signed == true}")).by("u")), "signed");
  assert.equal(decides(b.by("u")), "u_approved");
  assert.equal(approvedKey("Step-1.a"), "Step_1_a_approved", "a name a condition can ask about");
  assert.ok((await m.fromXML(DIAGRAM) as any).rootElement.diagrams.length, "a new drawing has something to show");
});
