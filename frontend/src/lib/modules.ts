// Base modules: apps the platform brings along, to begin an organisation with
// or to add later. What they are is told by the server; no page knows one.
import type { Text } from "@lowcode/core/text";
import { t } from "./i18n.ts";

export type Contents = { caseTypes: number; forms: number; pages: number; dashboards: number; reports: number; lists: number };
export type Module = {
  key: string; title: Text; about: Text; builtIn: Text; notes: Text; version: string; app?: string; caseTypes: { key: string; name: string }[]; contents: Contents;
  /** it cannot be read, so it cannot be chosen */ problem?: string;
  /** this organisation has parts of it */ here?: boolean; /** when it was brought in last */ last?: { version: string; at: string };
};
/** What a new organisation got from a module. */
export type ModuleMade = { key: string; version: string; title: Text; app?: string; /** missing from an older server */ appId?: string; release?: number; caseTypes: string[]; roles?: { key: string; name: Text }[]; everyone?: boolean; /** its pages for the public wait in the draft */ site?: boolean; /** its app is a draft until these systems are chosen */ waits?: Text[] };

const KINDS: [keyof Contents, string][] = [["caseTypes", "Case types"], ["forms", "Forms"], ["pages", "Pages"], ["dashboards", "Dashboards"], ["reports", "Reports"], ["lists", "Choice lists"]];

/** What a module holds, in one line; what it has none of is left out. */
export const brings = (c: Contents) => KINDS.filter(([k]) => c[k] > 0).map(([k, w]) => `${t(w)} ${c[k]}`).join(", ");
