// The drawn flow as bpmn-js keeps it (business objects of bpmn-moddle), and
// the parts of it the system works out itself before it is saved.
import { bare } from "@lowcode/core/cond";

/** A flow that goes straight from start to end: something to begin with. */
export const BLANK = `<?xml version="1.0" encoding="UTF-8"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL"><process id="p"><startEvent id="start"/><endEvent id="end"/><sequenceFlow id="f1" sourceRef="start" targetRef="end"/></process></definitions>`;

/** A drawing starts with start → one task → end, laid out so the editor shows it. */
export const DIAGRAM = `<?xml version="1.0" encoding="UTF-8"?>
<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:bpmndi="http://www.omg.org/spec/BPMN/20100524/DI" xmlns:dc="http://www.omg.org/spec/DD/20100524/DC" xmlns:di="http://www.omg.org/spec/DD/20100524/DI" id="defs" targetNamespace="http://bpmn.io/schema/bpmn">
<process id="p" isExecutable="true"><startEvent id="start"/><userTask id="task_1" name="First step"/><endEvent id="end"/>
<sequenceFlow id="f1" sourceRef="start" targetRef="task_1"/><sequenceFlow id="f2" sourceRef="task_1" targetRef="end"/></process>
<bpmndi:BPMNDiagram id="d"><bpmndi:BPMNPlane id="pl" bpmnElement="p">
<bpmndi:BPMNShape id="start_di" bpmnElement="start"><dc:Bounds x="100" y="122" width="36" height="36"/></bpmndi:BPMNShape>
<bpmndi:BPMNShape id="task_1_di" bpmnElement="task_1"><dc:Bounds x="200" y="100" width="160" height="80"/></bpmndi:BPMNShape>
<bpmndi:BPMNShape id="end_di" bpmnElement="end"><dc:Bounds x="430" y="122" width="36" height="36"/></bpmndi:BPMNShape>
<bpmndi:BPMNEdge id="f1_di" bpmnElement="f1"><di:waypoint x="136" y="140"/><di:waypoint x="200" y="140"/></bpmndi:BPMNEdge>
<bpmndi:BPMNEdge id="f2_di" bpmnElement="f2"><di:waypoint x="360" y="140"/><di:waypoint x="430" y="140"/></bpmndi:BPMNEdge>
</bpmndi:BPMNPlane></bpmndi:BPMNDiagram></definitions>`;

type Bo = any; // a moddle element: read and written by its BPMN names
const CHOICE = ["bpmn:ExclusiveGateway", "bpmn:InclusiveGateway"];
export const condOf = (flow: Bo): string => bare(flow?.conditionExpression?.body);
/** The yes/no field an approval fills in when nobody chose another one. */
export const approvedKey = (id: string) => `${id.replace(/\W/g, "_")}_approved`;

/** The lines out of a choice that carry no condition: one of them is the way for every other case. */
export const openLines = (gateway: Bo): Bo[] => (gateway.outgoing ?? []).filter((f: Bo) => !condOf(f));
export const isChoice = (bo: Bo) => CHOICE.includes(bo?.$type) && (bo.outgoing ?? []).length > 1;

/** The field a step decides: the one its group or the choice right after it asks. */
export function decides(step: Bo, panelDecision?: string): string {
  if (panelDecision) return panelDecision;
  for (const f of step.outgoing ?? []) for (const g of f.targetRef?.$type === "bpmn:ExclusiveGateway" ? f.targetRef.outgoing ?? [] : []) {
    const m = /^([A-Za-z_]\w*) == true$/.exec(condOf(g));
    if (m) return m[1];
  }
  return approvedKey(step.id);
}

/**
 * Before saving: the line without a condition becomes the default of its
 * choice, and a step whose outcome is asked anywhere says so, which gives the
 * person Approve and Reject even when the choice does not follow directly.
 */
export function tidyFlow(nodes: Bo[], asked: (string | undefined)[] = []): void {
  const said = [...asked, ...nodes.flatMap((n) => (n.outgoing ?? []).map(condOf))].filter(Boolean).join("\n");
  for (const n of nodes) {
    if (isChoice(n)) {
      const free = openLines(n);
      n.set("default", free.includes(n.default) ? n.default : free.length === 1 ? free[0] : undefined);
    } else if (n.$type === "bpmn:UserTask") {
      const own = approvedKey(n.id), has = n.$attrs["cm:outcome"];
      if (has && has !== own) continue; // names another field: set by the stages
      n.set("cm:outcome", !n.$attrs["cm:panel"] && new RegExp(`\\b${own}\\b`).test(said) ? own : undefined);
    }
  }
}
