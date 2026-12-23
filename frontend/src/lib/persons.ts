// People as the administrator's pages know them.
import type { UserAttribute, UserProfile, UserType } from "./api";

export type PersonLine = UserProfile & { state: "active" | "off" | "ended"; needs?: string[]; until?: string; emailSelf?: boolean };
export type PeopleList = { items: PersonLine[]; total: number };
export type PersonView = PersonLine & { signIn?: string; password: boolean; locked?: string; second: boolean; openWork: number; lastAdmin?: boolean };
export type PeopleFilter = { q?: string; role?: string; org?: string; below?: boolean; state?: string; need?: string; sort?: string };
export type Because = { by: "role" | "name" | "everyone" | "open" | "duty"; what?: string; until?: string };
export type AccessLine = { kind: "right" | "app" | "cases" | "queue" | "area"; app?: string; name: string; can?: string; reach?: string; opens?: boolean; without?: string[]; why: Because[] };
export type PersonAccess = { works: boolean; all: boolean; lines: AccessLine[]; closed?: string[] };
/** What the pages offer to choose from. */
export type PeopleChoices = { roles: string[]; attrs: UserAttribute[]; types: UserType[]; local: boolean; mail: boolean };

/** Why an account needs a look. */
export const NEEDS: Record<string, string> = {
  never: "Never signed in", noRole: "Has no role", noOrg: "Has no organisation", orgClosed: "The organisation is not in use",
  endsSoon: "The account ends within 30 days", longAway: "Not seen for 90 days", openWork: "Still holds open work",
};
export const STATES: Record<string, string> = { active: "Active", off: "Switched off", ended: "Has ended" };
export const RIGHTS: Record<string, string> = { "cm:admin": "Administrator", "cm:supervisor": "Supervisor", "cm:designer": "App designer", "cm:approver": "Version approver", "cm:orgadmin": "Organisation administrator", "cm:auditor": "Auditor" };
export const ownRoles = (rs?: string[]) => (rs ?? []).filter((r) => !r.startsWith("cm:"));

export function query(f: PeopleFilter, page: number, size: number): string {
  const p = new URLSearchParams();
  Object.entries(f).forEach(([k, v]) => { if (v) p.set(k, v === true ? "1" : String(v)); });
  p.set("page", String(page)); p.set("size", String(size));
  return p.toString();
}

/** Only what somebody changed, so that two people at once do not undo each other. */
export function changed<T extends Record<string, unknown>>(was: T, now: T): Partial<T> {
  return Object.fromEntries(Object.entries(now).filter(([k, v]) => JSON.stringify(v ?? "") !== JSON.stringify(was[k] ?? ""))) as Partial<T>;
}
