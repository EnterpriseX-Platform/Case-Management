import { locale, t } from "./i18n.ts";
import { amountText, numberText, unitOf } from "./numbers.ts";
import { orgNames } from "./orgs.ts";
import { peopleNames } from "./people.ts";
export const statusLabel: Record<string, string> = {
  draft: "Draft", in_review: "In review", approved: "Approved", published: "Published", deprecated: "Deprecated",
  archived: "Archived", running: "In progress", completed: "Completed", failed: "Failed", cancelled: "Cancelled",
  open: "Unassigned", claimed: "Claimed", done: "Done",
};

export function th(s?: string) {
  return (s && t(statusLabel[s] ?? s)) || "-";
}

/** A time for a datetime-local box, in the time zone of the reader, and back. */
export const toLocal = (s?: string) => { if (!s) return ""; const d = new Date(s); return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16); };
export const fromLocal = (s: string) => (s ? new Date(s).toISOString() : undefined);

/** The day only. */
export const date = (s?: string) => (s ? new Date(s).toLocaleDateString(locale(), { dateStyle: "medium" }) : "");

export function dt(s?: string) {
  if (!s) return "-";
  const d = new Date(s);
  return d.toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" });
}

/** An amount: satang are written with both digits, or not at all. */
export function money(v: unknown) {
  const n = Number(v);
  return Number.isFinite(n) ? amountText(n) : String(v ?? "");
}

export function overdue(due?: string) {
  return !!due && new Date(due).getTime() < Date.now();
}

/** Label of a multi-instance item (e.g. which department a parallel task is for). */
export function loopLabel(input?: Record<string, unknown>, assignee?: string) {
  const v = input?.loopLabel ?? Object.entries(input ?? {}).find(([k, x]) => k !== "loopCounter" && x !== "" && ["string", "number"].includes(typeof x))?.[1];
  // a vote gives each member a task of their own: the name stands there already
  return v && v !== assignee ? ` · ${peopleNames[String(v)] ?? String(v)}` : "";
}

/** Display value of a case data field: option labels, yes/no, numbers. */
export function fieldValue(v: unknown, f?: { type?: string; decimals?: number; unit?: string; options?: { value: string; label: string; color?: string }[] }): string {
  if (v === undefined || v === null || v === "") return "-";
  const opt = (x: unknown) => f?.options?.find((o) => o.value === String(x))?.label ?? String(x);
  const name = (x: unknown) => (x && typeof x === "object" && "name" in x ? String((x as { name: unknown }).name) : opt(x)); // file references
  if (Array.isArray(v) && v.some((x) => x && typeof x === "object" && !("name" in x))) return `${v.length} ${t("rows")}`; // a table: shown as one where there is room
  if (Array.isArray(v)) return v.map((x) => (f?.type === "user" ? peopleNames[String(x)] ?? String(x) : name(x))).join(", ");
  if (v && typeof v === "object" && "name" in v) return name(v);
  if (f?.options?.length) return opt(v);
  if (f?.type === "user") return peopleNames[String(v)] ?? String(v);
  if (f?.type === "org") return orgNames[String(v)] ?? String(v);
  if (f?.type === "date" && typeof v === "string" && /^\d{4}-\d{2}-\d{2}$/.test(v)) return new Date(v + "T00:00:00").toLocaleDateString(locale(), { dateStyle: "medium" });
  if (f?.unit && unitOf(f)) return `${fieldValue(v, { ...f, unit: undefined })} ${f.unit}`;
  const own = f && numberText(f, v);
  if (own !== undefined) return own;
  if (f?.type === "money") return money(v);
  if (f?.type === "number" || typeof v === "number") return Number.isFinite(Number(v)) ? Number(v).toLocaleString(locale(), { maximumFractionDigits: 2 }) : String(v);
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
