// What a drawn flow says about its steps.
import type { DataModel } from "@lowcode/core/types";
import type { ScoreRules } from "./scores";

/** A flow as it is kept: the drawing, and the data its steps work on. */
export type Drawing = { id: string; processKey: string; no: number; bpmn: string; fiscalYear?: number; model?: (DataModel & { lifecycle?: { stages: unknown[]; detached?: boolean }; decisions?: { key: string; name: string }[]; connectors?: { key: string; name: string }[] }) | null };
export type Binding = {
  versionId?: string; nodeId: string; ui: "form" | "external" | "none"; decision?: string; formKey?: string; screenKey?: string;
  url?: string; embed?: boolean; role?: string; sla?: string; enabled?: boolean; condition?: string;
  route?: Routing; goal?: string; urgency?: number; escalate?: Escalation[]; confirm?: boolean; /** a numbered copy is kept when it is sent; several may be decided at once */ keepCopy?: boolean; bulk?: boolean;
};
export type Step = { nodeId: string; name: string; type: string; lane?: string; human: boolean; role?: string; sla?: string; group?: Panel; /** it ends with yes or no */ decides?: boolean; binding: Binding };
/** A step answered by several people (cm:panel in the flow). */
export type Panel = ScoreRules & {
  kind: "vote" | "levels" | "score"; rule?: string; role?: string; field?: string; /** the column of field that names the person, when it is a table */ column?: string; amount?: string;
  levels?: { name?: string; role: string; upTo?: number }[]; decision?: string; result?: string; waitAll?: boolean; notRequester?: boolean;
  /** of a group that gives points: roles that read them by name, and whether who opened the case hears the result */ seenBy?: string[]; tellRequester?: boolean;
  /** who has answered reads the others from then on */ after?: boolean; /** the form the chair fills in beside the outcome */ chairForm?: string;
};
export type Routing = { mode?: string; queue?: string; user?: string; skill?: string; expr?: string; related?: string; fallbackQueue?: string; fallbackRole?: string; notSame?: string[] };
export type Escalation = { at: "goal" | "deadline"; do: "notify" | "urgency" | "reassign" | "queue"; target?: string; amount?: number; /** a reminder: so long before or after, then again and again */ wait?: string; before?: boolean; every?: string; times?: number };
