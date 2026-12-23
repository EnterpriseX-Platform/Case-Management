import assert from "node:assert/strict";
import { test } from "node:test";
import { stepName, stepsOf } from "../src/lib/stepnames.ts";

const X = `<bpmn:definitions><bpmn:process id="p" name="P"><bpmn:startEvent id="s"/><bpmn:userTask name="ตรวจ &amp; อนุมัติ" id="t1"><bpmn:incoming>a</bpmn:incoming></bpmn:userTask>
<userTask id='t2' name='ส่ง'/><bpmn:exclusiveGateway id="g" name="G"/><bpmn:subProcess id="sp" name="ย่อย"></bpmn:subProcess></bpmn:process></bpmn:definitions>`;
test("steps by name, whatever the order of what the file says", () => {
  assert.deepEqual(stepsOf(X), [{ id: "s", name: "" }, { id: "t1", name: "ตรวจ & อนุมัติ" }, { id: "t2", name: "ส่ง" }, { id: "sp", name: "ย่อย" }]);
  assert.deepEqual(stepsOf(undefined), []);
});
test("a step gone from the new version is named by the old one", () => {
  assert.equal(stepName("t2", [{ id: "x", name: "X" }], stepsOf(X)), "ส่ง");
  assert.equal(stepName("s", stepsOf(X)), "");
});
