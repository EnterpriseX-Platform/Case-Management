import { t } from "./i18n";
import { orgNames } from "./orgs";
export const statusLabel: Record<string, string> = {
  draft: "Draft", in_review: "In review", approved: "Approved", published: "Published", deprecated: "Deprecated",
  archived: "Archived", running: "In progress", completed: "Completed", failed: "Failed", cancelled: "Cancelled",
  open: "Unassigned", claimed: "Claimed", done: "Done",
};

export function th(s?: string) {
  return (s && t(statusLabel[s] ?? s)) || "-";
}

export function dt(s?: string) {
  if (!s) return "-";
  const d = new Date(s);
  return d.toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" });
}

export function money(v: unknown) {
  const n = Number(v);
  return Number.isFinite(n) ? n.toLocaleString("en-GB", { maximumFractionDigits: 2 }) : String(v ?? "");
}

export function overdue(due?: string) {
  return !!due && new Date(due).getTime() < Date.now();
}

/** Evaluates simple visibleIf expressions like `a < b`, `x == 'y'` against data. */
export function visible(expr: string | undefined, data: Record<string, unknown>) {
  if (!expr) return true;
  try {
    const names = Object.keys(data).filter((k) => /^[A-Za-z_]\w*$/.test(k));
    // eslint-disable-next-line no-new-func
    const fn = new Function(...names, `return (${expr.replace(/([^=!<>])==(?!=)/g, "$1===").replace(/!=(?!=)/g, "!==")});`);
    return !!fn(...names.map((k) => data[k]));
  } catch {
    return true;
  }
}

/** Label of a multi-instance item (e.g. which department a parallel task is for). */
export function loopLabel(input?: Record<string, unknown>) {
  const v = Object.entries(input ?? {}).find(([k]) => k !== "loopCounter");
  return v ? ` · ${String(v[1])}` : "";
}

/** Display value of a case data field: option labels, yes/no, numbers. */
export function fieldValue(v: unknown, f?: { type?: string; options?: { value: string; label: string }[] }) {
  if (v === undefined || v === null || v === "") return "-";
  const opt = (x: unknown) => f?.options?.find((o) => o.value === String(x))?.label ?? String(x);
  const name = (x: unknown) => (x && typeof x === "object" && "name" in x ? String((x as { name: unknown }).name) : opt(x)); // file references
  if (Array.isArray(v)) return v.map(name).join(", ");
  if (v && typeof v === "object" && "name" in v) return name(v);
  if (f?.options?.length) return opt(v);
  if (f?.type === "org") return orgNames[String(v)] ?? String(v);
  if (f?.type === "date" && typeof v === "string" && /^\d{4}-\d{2}-\d{2}$/.test(v)) return new Date(v + "T00:00:00").toLocaleDateString("en-GB", { dateStyle: "medium" });
  if (f?.type === "money" || f?.type === "number" || typeof v === "number") return money(v);
  if (f?.type === "boolean" || typeof v === "boolean") return v ? t("Yes") : t("No");
  return String(v);
}

/** ISO-8601 duration (P5D, PT4H, P1DT12H, P2W) in words: "5 days", "4 hours". Anything else is returned as is. */
export function dur(iso?: string) {
  if (!iso) return "";
  const m = /^P(?:(\d+)Y)?(?:(\d+)M)?(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$/.exec(iso.trim().toUpperCase());
  if (!m || iso.trim().length < 3) return iso;
  const units = ["year", "month", "week", "day", "hour", "minute", "second"];
  const parts = units.map((u, i) => { const n = Number(m[i + 1] || 0); return n ? `${n} ${t(n === 1 ? u : u + "s")}` : ""; }).filter(Boolean);
  return parts.length ? parts.join(" ") : iso;
}

/** Duration choices for Dropdown: value stays ISO-8601, label in words. */
export const durOpts = (list: string[]) => list.map((x) => ({ value: x, label: dur(x) }));

const NODE_TYPES: Record<string, string> = {
  startEvent: "Start", endEvent: "End", userTask: "Task", manualTask: "Task", task: "Task", serviceTask: "Automation",
  scriptTask: "Automation", sendTask: "Send message", receiveTask: "Wait for a message", businessRuleTask: "Rule",
  exclusiveGateway: "Decision", inclusiveGateway: "Decision", parallelGateway: "Split / join", eventBasedGateway: "Wait for first event",
  intermediateCatchEvent: "Wait", intermediateThrowEvent: "Event", boundaryEvent: "Event", callActivity: "Sub-case", subProcess: "Sub-process",
};
/** Plain name of a BPMN element type (userTask → Task). */
export const nodeType = (type?: string) => t(NODE_TYPES[type ?? ""] ?? type ?? "");
