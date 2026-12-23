"use client";
// What only the drawing of a flow asks of the system around. Give it as
// configure({ "flow:drawings": … }).
import { useEffect } from "react";
import { ask } from "@lowcode/core/host";
import type { Problem } from "@lowcode/core/problems";
import type { Binding, Drawing, Step } from "./types";

export type Drawings = {
  steps: (id: string) => Promise<Step[]>;
  /** What is wrong with the flow as it was saved last. */
  problems?: (id: string) => Promise<Problem[]>;
  /** Keeps the drawing, then what was set for each step it now has. */
  save: (id: string, d: { bpmn: string; fiscalYear: number }, settings: (steps: Step[]) => Binding[]) => Promise<{ version: Drawing; warnings?: string[] }>;
};
export const drawingsOf = () => ask<Drawings>("flow:drawings");

const plainStep = () => (typeof location === "undefined" ? null : new URLSearchParams(location.search).get("step"));
/** Opens the step an address asks for (?step=…), once the page can; asking for the same one again works too. */
export function useAskedStep(ready: boolean, open: (node: string) => void) {
  const step = (ask<() => string | null>("flow:useStep") ?? plainStep)();
  useEffect(() => {
    if (!ready || !step) return;
    open(step);
    window.history.replaceState(null, "", window.location.pathname);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ready, step]);
}
