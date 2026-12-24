// The history of a case told in words: who did what, on which step, and what
// changed by it. Nothing here ever shows the inner key of a field, a step or
// a role: what has no name for people is only counted.
import { actionName, changes } from "./audit.ts";
import type { Audit, DataFieldDef, EventRec } from "./api";
import { t } from "./i18n.ts";
import type { Change, RowChange } from "@lowcode/forms/differences";
import { rowDiff } from "@lowcode/forms/rowdiff";

/** One change: a value before and after, or the rows of a table that differ. */
export type Told1 = { label: string; from?: string; to?: string; rows?: { no: number; name?: string; kind: RowChange["kind"]; cells: Told1[] }[] };
export type Told = {
  at: string; by: string; /** what happened, without the person */ text: string;
  /** a new part of the way begins */ stage?: boolean; tone?: "good" | "bad" | "back";
  /** what the person wrote about it */ note?: string;
  changes: Told1[];
  /** changed values that have no name for people */ others: number;
  /** only of interest to who wants to know everything */ minor?: boolean; erased?: boolean;
};
export type Teller = {
  fields: DataFieldDef[]; people: Record<string, string>;
  /** step id to its name */ steps: Record<string, string>; /** work id to the name of its step */ work: Record<string, string>;
  /** a role in words, "" when it has none */ role: (r?: string) => string; stage: (k?: string) => string;
  /** a value as the form shows it */ value: (v: unknown, f?: DataFieldDef) => string;
};

const MINOR = /^(file\.(preview|download|class)|case\.print|field\.view|work\.(claim|release)|notice\.ack|letter\.open|case\.view)$/;
/** Written like a key and not like a name: agency-head, a_b.c, m4k2. */
export const isKey = (s: string) => /^[a-z0-9]+([-_.:][a-z0-9]+)*$/.test(s);

const words = (v: unknown) => (typeof v === "string" ? v.trim() : "");
const quoted = (s: string) => (s ? ` “${s}”` : "");
/** A sentence with names in it; one that is not known any more leaves no gap. */
const fill = (s: string, v: Record<string, string>) => t(s).replace(/\{(\w+)\}/g, (_, k) => v[k] ?? "").replace(/ {2,}/g, " ").trim();

/** What somebody wrote themselves while answering a step: the long texts of the answer. */
function remark(a: Audit, fields: DataFieldDef[]) {
  if (a.action !== "work.complete") return "";
  const d = (a.data?.data ?? {}) as Record<string, unknown>;
  return fields.filter((f) => f.type === "longtext" || f.type === "textarea").map((f) => words(d[f.key])).filter(Boolean).join("\n");
}

const isTable = (v: unknown) => Array.isArray(v) && v.some((x) => x && typeof x === "object" && !("name" in x));

/** Rows of a table in words; a table inside a row the same way. */
function table(rs: RowChange[], tell: Teller): NonNullable<Told1["rows"]> {
  const cell = (c: Change): Told1 => (c.rows ? { label: c.field.label, rows: table(c.rows, tell) } : { label: c.field.label, from: tell.value(c.was, c.field), to: tell.value(c.now, c.field) });
  return rs.map((r) => ({ no: r.no, name: r.name || undefined, kind: r.kind, cells: r.cells.map(cell) }));
}

function changed(a: Audit, tell: Teller) {
  const d = a.data ?? {};
  // a correction by hand keeps the values under "after"
  const all = changes(a.action === "case.vars" ? { before: d.before, data: d.after } : d).filter((c) => c.was);
  const named = { ...(d.labels && typeof d.labels === "object" ? (d.labels as Record<string, string>) : {}) };
  const out: Told["changes"] = []; let others = 0;
  for (const c of all) {
    const f = tell.fields.find((x) => x.key === c.key), label = f?.label || named[c.key];
    if (!label || label === c.key && isKey(label)) { others++; continue; }
    if (isTable(c.from) || isTable(c.to)) {
      const n = (v: unknown) => (Array.isArray(v) ? v.length : 0), was = n(c.from), now = n(c.to);
      const rows = f?.columns?.length ? table(rowDiff(f.columns, c.from, c.to), tell) : [];
      out.push({ label, ...(was === now ? {} : { from: `${was} ${t("rows")}`, to: `${now} ${t("rows")}` }), ...(rows.length ? { rows } : {}) });
    } else out.push({ label, from: tell.value(c.from, f), to: tell.value(c.to, f) });
  }
  return { changes: out, others };
}

/** What an entry says, without who did it. */
export function sentence(a: Audit, tell: Teller): { text: string; tone?: Told["tone"]; note?: string } {
  const d = a.data ?? {}, why = words(d.reason);
  const node = (n: unknown) => { const s = tell.steps[String(n ?? "")] ?? ""; return s && !(isKey(s) && s === n) ? s : ""; };
  const step = words(d.name) || node(d.node) || tell.work[String(d.work ?? "")] || "", on = quoted(step);
  const to = () => tell.people[String(d.to ?? "")] || words(d.roleName) || tell.role(words(d.role)) || "";
  const task = quoted(words(d.name)).trim(), number = words(d.number);
  switch (a.action) {
    case "case.start": { const c = d.clock as { name?: string } | undefined; return { text: c ? fill("Opened by the clock: {rule}", { rule: words(c.name) }) : t("Opened this case") }; }
    case "case.reopen": return { text: `${t("Opened the case again at the step")}${quoted(words(d.toName) || node(d.to))}`, note: why };
    case "case.child": return { text: fill(d.closed ? "The sub-case {number} was closed again" : "The sub-case {number} was opened again", { number }) };
    case "case.earlier": return { text: fill("The earlier case {number} was opened again", { number }) };
    case "extra.add": {
      const org = words(d.org), role = words(d.role), who = tell.people[String(d.to ?? "")] || words(d.roleName) || tell.role(org && !role.startsWith("org:") ? `org:${org}${role ? `|${role}` : ""}` : role);
      return { text: who ? fill("Added the task {task} for {who}", { task, who }) : fill("Added the task {task}", { task }), note: words(d.ask) };
    }
    case "extra.done": return { text: fill("Finished the task {task}", { task }), note: words(d.reply) };
    case "extra.back": return d.ended ? { text: fill("The task {task} ended with the case", { task }) } : { text: fill("Took the task {task} back", { task }), tone: "back", note: why };
    case "extra.free": return { text: fill("The case does not wait for the task {task} any more", { task }) };
    case "work.complete": {
      const how = d.approved === true ? { text: `${t("Approved")}${on}`, tone: "good" as const } : d.approved === false ? { text: `${t("Did not approve")}${on}`, tone: "bad" as const } : { text: `${t("Finished the step")}${on}` };
      return { ...how, text: how.text + (d.confirmed ? ` ${t("and confirmed who they are")}` : ""), note: d.together ? words(d.remark) : "" };
    }
    case "work.sendback": { const back = words(d.toName) || node(d.to); return { text: `${t("Sent back")}${on}${back ? ` ${t("to the step")}${quoted(back)}` : ""}`, tone: "back", note: why }; }
    case "work.point": return { text: `${t(d.done === false ? "Marked as not dealt with yet" : "Marked as dealt with")}${quoted(words(d.label))}` };
    case "work.claim": return { text: `${t("Took the step")}${on}` };
    case "work.release": return { text: `${t("Gave the step back")}${on}` };
    case "work.take": return { text: `${t("Took the step over from a colleague")}${on}` };
    case "work.standin": return { text: `${t("While somebody is away the step goes to")} ${to() || t("a stand-in")}` };
    case "work.reassign": return { text: `${t("Handed the step")}${on} ${t("over to")} ${to() || t("somebody else")}` };
    case "case.move": { const n = node(d.to); return { text: n ? `${t("Moved the case to the step")}${quoted(n)}` : t("Moved the case to another step"), note: why }; }
    case "case.skip": case "step.skip": return { text: `${t("Skipped the step")}${on}`, note: why };
    case "case.cancel": return { text: t("Cancelled the case"), tone: "bad", note: why };
    case "case.vars": return { text: t("Corrected the data of the case"), note: why };
    case "case.migrate": return { text: t("Moved the case to the new version of its steps") };
    case "case.hold": case "case.release": return { text: actionName(a.action), note: why };
    default:
      if (a.action.startsWith("file.")) return { text: `${actionName(a.action)}${quoted(words(d.name))}`, note: why, tone: a.action === "file.infected" ? "bad" : undefined };
      if (a.action.startsWith("action.")) return { text: words(d.label) || t("Did an action on a case") };
      { const n = actionName(a.action); return { text: isKey(n) ? t("Something was recorded") : n, note: why }; }
  }
}

/** The whole history, newest first. */
export function story(audit: Audit[], events: EventRec[], tell: Teller): Told[] {
  const stages: Told[] = events.filter((x) => x.type === "stage").map((x) => {
    const n = tell.stage(x.node);
    return { at: x.at, by: x.by ?? "", text: n && !isKey(n) ? n : t("The next stage"), stage: true, changes: [], others: 0 };
  });
  const rows: Told[] = audit.filter((a) => a.action !== "case.view").map((a) => {
    const s = sentence(a, tell), note = [s.note, remark(a, tell.fields)].filter(Boolean).join("\n");
    return { at: a.at, by: a.actor, ...s, note: note || undefined, ...changed(a, tell), minor: MINOR.test(a.action), erased: !!a.data?.erased };
  });
  return [...stages, ...rows].sort((a, b) => b.at.localeCompare(a.at));
}
