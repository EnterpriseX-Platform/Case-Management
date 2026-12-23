"use client";
// bpmn-js wrappers: a full modeler for designers and a read-only viewer that
// highlights where a case currently is and the path it has walked.
import { forwardRef, useEffect, useImperativeHandle, useRef } from "react";
import { FlowDiagram } from "./FlowDiagram";
import "bpmn-js/dist/assets/diagram-js.css";
import "bpmn-js/dist/assets/bpmn-js.css";
import "bpmn-js/dist/assets/bpmn-font/css/bpmn-embedded.css";

export type ModelerHandle = { getXML: () => Promise<string>; selected: () => string | undefined };

export const EMPTY = `<?xml version="1.0" encoding="UTF-8"?>
<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:bpmndi="http://www.omg.org/spec/BPMN/20100524/DI"
 xmlns:dc="http://www.omg.org/spec/DD/20100524/DC" xmlns:cm="http://enterprisex.io/schema/cm/1.0" id="defs" targetNamespace="http://enterprisex.io/cm">
 <process id="process_1" isExecutable="true"><startEvent id="start"/></process>
 <bpmndi:BPMNDiagram id="d"><bpmndi:BPMNPlane id="p" bpmnElement="process_1">
  <bpmndi:BPMNShape id="start_di" bpmnElement="start"><dc:Bounds x="100" y="100" width="36" height="36"/></bpmndi:BPMNShape>
 </bpmndi:BPMNPlane></bpmndi:BPMNDiagram></definitions>`;

// cm: extension attributes are kept as generic attributes by bpmn-moddle, so
// no custom moddle descriptor is needed for round-trip.

export const Modeler = forwardRef<ModelerHandle, { xml: string; readOnly?: boolean; onSelect?: (id?: string, name?: string, type?: string) => void }>(
  function Modeler({ xml, readOnly, onSelect }, ref) {
    const el = useRef<HTMLDivElement>(null);
    const inst = useRef<any>(null);
    const sel = useRef<string | undefined>(undefined);
    useImperativeHandle(ref, () => ({
      getXML: async () => (await inst.current.saveXML({ format: true })).xml as string,
      selected: () => sel.current,
    }));
    useEffect(() => {
      let dead = false;
      (async () => {
        if (readOnly) return; // read-only flows use the case flow diagram
        const Mod = (await import("bpmn-js/lib/Modeler")).default;
        const { rfRendererModule } = await import("./rfRenderer");
        if (dead || !el.current) return;
        const m = new Mod({ container: el.current, additionalModules: [rfRendererModule] });
        inst.current = m;
        await m.importXML(xml || EMPTY);
        (m.get("canvas") as any).zoom("fit-viewport");
        (m.get("eventBus") as any).on("selection.changed", (e: any) => {
          const s = e.newSelection?.[0]?.businessObject;
          sel.current = s?.id;
          onSelect?.(s?.id, s?.name, s?.$type?.replace("bpmn:", ""));
        });
      })();
      return () => { dead = true; inst.current?.destroy(); };
      // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [xml, readOnly]);
    if (readOnly) return <div className="bpmn-ro"><FlowDiagram xml={xml || EMPTY} /></div>;
    return <div className="bpmn bpmn-rf" ref={el} />;
  });



export function Viewer({ xml, active = [], done = [] }: { xml: string; active?: string[]; done?: string[] }) {
  return <FlowDiagram xml={xml} active={active} done={done} />;
}

/** Read-only flow with figures under steps and a shade by load. */
export function MonitorViewer({ xml, labels, heat, selected, onSelect }: {
  xml: string; labels: Record<string, string>; heat: Record<string, 0 | 1 | 2 | 3>; selected?: string; onSelect?: (id: string) => void;
}) {
  return <FlowDiagram xml={xml} labels={labels} heat={heat} selected={selected} onSelect={onSelect} />;
}
