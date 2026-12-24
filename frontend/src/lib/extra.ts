// Tasks people add to a case beside its steps: how they are ordered and shown,
// and what is sent when one is added.
import type { FileRef, Form } from "@lowcode/core/types";
import { t } from "./i18n.ts";
import { say } from "./say.ts";

/** Exactly one of user, role, queue and org; an org may have a role beside it. */
export type ExtraWho = { user?: string; role?: string; queue?: string; org?: string };
export type ExtraOffer = { key: string; title: string; ask?: string; who: ExtraWho; whoName?: string; due?: string; remind?: number; formKey?: string; before?: string; beforeName?: string; open?: boolean };
export type ExtraRow = {
  id: string; title: string; ask?: string; by: string; byName?: string; at: string; who: ExtraWho; whoName?: string; dueAt?: string; status: string;
  before?: string; beforeName?: string; open?: boolean; /** since when nobody can do it */ nobody?: string; mine?: boolean; mayBack?: boolean;
  doneBy?: string; doneName?: string; doneAt?: string; backBy?: string; backName?: string; backWhy?: string; /** it ended with the case */ ended?: boolean;
} & ExtraReply;
export type ExtraReply = { reply?: string; files?: Pick<FileRef, "id" | "name">[]; form?: Form; data?: Record<string, unknown> };
type Named = { key: string; name: string };
export type ExtraPage = {
  may: boolean; free: boolean; list: ExtraRow[];
  templates?: ExtraOffer[]; forms?: Named[]; steps?: { node: string; name: string; /** the case stands there */ now?: boolean }[]; roles?: (Named & { people: number })[]; queues?: Named[];
};
/** What GET /api/work/{id} says of an added task, and of a step that waits for some. */
export type ExtraAsked = { ask?: string; by: string; byName?: string; at: string; beforeName?: string } & ExtraReply;
export type HeldBy = { /** missing for who may not know of the task */ id?: string; title?: string; whoName?: string; dueAt?: string; nobody?: string };

const ORG = "org:";
/** The people of a unit that work waits for, "org:1205|head", in words; undefined for any other role. */
export function poolName(role: string | undefined, unit: (code: string) => string, words: (role: string) => string): string | undefined {
  if (!role?.startsWith(ORG)) return undefined;
  const [code, r] = role.slice(ORG.length).split("|");
  return [unit(code) || code, r && words(r)].filter(Boolean).join(", ");
}
/** Work that waits for a queue or a unit names no role one could choose. */
export const isPool = (role: string) => role.startsWith("queue:") || role.startsWith(ORG);

export const goesOn = (x: { status: string }) => x.status === "open" || x.status === "claimed";
const SHOWN = 3;
/** Those that go on first; of the others only as many as make three together, the rest when asked for. */
export function inOrder(list: ExtraRow[]): { now: ExtraRow[]; earlier: ExtraRow[] } {
  const open = list.filter(goesOn), over = list.filter((x) => !goesOn(x)), n = Math.max(0, SHOWN - open.length);
  return { now: [...open, ...over.slice(0, n)], earlier: over.slice(n) };
}

export type WhoKind = "user" | "role" | "queue" | "org";
/** A task while it is written. */
export type ExtraDraft = {
  /** of the prepared one, "" for another task */ key: string; title: string; ask: string;
  kind: WhoKind; who: string; /** in the unit */ role: string;
  due: "" | "length" | "day"; length: string; day: string; remind: number;
  formKey: string; before: string; open: boolean;
};
export const LENGTH = "P5D";
export function startExtra(o?: ExtraOffer): ExtraDraft {
  const w = o?.who ?? {}, kind: WhoKind = w.org ? "org" : w.queue ? "queue" : w.role ? "role" : "user";
  return {
    key: o?.key ?? "", title: o?.title ?? "", ask: o?.ask ?? "", kind, who: w.org || w.queue || w.role || w.user || "", role: w.org ? w.role ?? "" : "",
    due: o?.due ? "length" : "", length: o?.due || LENGTH, day: "", remind: o?.remind ?? 0, formKey: o?.formKey ?? "", before: o?.before ?? "", open: !!o?.open,
  };
}
/** What is still missing, in the words of the server where it has some. */
export function extraWrong(d: ExtraDraft): string | undefined {
  if (!d.title.trim()) return say("write what the task is");
  if (!d.who) return say("choose one person, role, queue or unit for the task");
  if (d.before && !d.due) return say("a task a step waits for needs a time it is due");
  if (d.due === "day" && !d.day) return t("Say when it is due");
  return undefined;
}
/** The body that adds it; the form of a prepared task is not asked for, it is always its own. */
export function extraBody(d: ExtraDraft) {
  return {
    ...(d.key ? { key: d.key } : {}), title: d.title.trim(), ...(d.ask.trim() ? { ask: d.ask.trim() } : {}),
    who: { [d.kind]: d.who, ...(d.kind === "org" && d.role ? { role: d.role } : {}) },
    ...(d.due === "length" ? { due: d.length } : d.due === "day" ? { dueAt: d.day } : {}),
    ...(d.due && d.remind > 0 ? { remind: d.remind } : {}),
    ...(!d.key && d.formKey ? { formKey: d.formKey } : {}), ...(d.before ? { before: d.before } : {}), open: d.open,
  };
}
