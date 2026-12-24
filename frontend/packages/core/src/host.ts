// What the parts ask of the system they stand in. Every answer is optional: a
// part leaves out what nobody answers for, and works with the rest. A system
// says once, before the first screen is drawn, where its data comes from:
//
//   configure({ people: () => fetch("/my/users").then((r) => r.json()) });
import type { ComponentType } from "react";
import type { Choice as ListedChoice } from "./choice";
import type { FileLimits, FileMeta, Form, Named, Purpose } from "./types";

export type Person = { /** the name fields and rules hold */ id: string; /** its id where the system has one: for addresses */ uid?: string; name?: string; active?: boolean; /** what tells people of one name apart */ same?: string };
export type ColType = "text" | "number" | "date" | "choice";
export type ListColumn = { key: string; name: string; type: ColType; options?: string[]; /** a form may bring it along */ give?: boolean };
/** A list whose entries can be the choices of a field. */
export type ChoiceList = { key: string; name: string; columns: ListColumn[]; count: number; parent?: string; parentName?: string };
export type Ask = { q?: string; within?: boolean; in?: string[]; only?: string[]; codes?: string[]; names?: string[]; cols?: string[]; year?: number; limit?: number };
export type Answer = { items: ListedChoice[]; known?: ListedChoice[]; more?: boolean };

export type LinkProps = React.AnchorHTMLAttributes<HTMLAnchorElement> & { href: string };

export type Host = {
  /** Which data is meant when the same page can show several (an app, a tenant): part of every cache key. */
  space?: () => string;
  /** How a link inside the system is drawn, and how a page is opened without one. */
  Link?: ComponentType<LinkProps>;
  useGo?: () => (href: string) => void;
  /** The address of something kept elsewhere; undefined: no link is offered. */
  href?: (what: "record" | "work" | "lists" | "list" | "form", key?: string) => string | undefined;

  /** What stands at the head of a printed page. Called while drawing, so it may use hooks. */
  useBrand?: () => { logo?: string; name?: string };

  people?: () => Promise<Person[]>;
  organisations?: () => Promise<{ code: string; name: string }[]>;
  /** Purposes a person can consent to. */
  purposes?: () => Promise<Purpose[]>;
  lists?: { all: () => Promise<ChoiceList[]>; /** outside: asked by somebody without an account */ ask: (list: string, q: Ask, outside: boolean) => Promise<Answer> };
  files?: {
    limits?: () => Promise<FileLimits>;
    upload: (files: File[], record?: string, /** key of the question they answer */ field?: string) => Promise<FileMeta[]>;
    read: (id: string, how: { preview?: boolean; record?: string; outside?: boolean }) => Promise<Blob>;
  };
  /** Values known about the person, by name ("person.name", "org.attr:region"), and which more there are. */
  first?: { values: (of: string[]) => Promise<Record<string, string>>; more?: () => Promise<{ person: { value: string; label: string }[]; org: { value: string; label: string }[] }> };
  /** Records of another kind a field can point at. */
  records?: { pick: (kind: string) => Promise<{ id: string; number: string; title?: string; hint?: string }[]>; values: (id: string) => Promise<Record<string, unknown>> };
  forms?: () => Promise<Form[]>;
  roles?: () => Promise<string[]>;
  queues?: () => Promise<Named[]>;
  processes?: () => Promise<Named[]>;

  // what one part alone asks for is typed there
  [part: `${string}:${string}`]: unknown;

  /** The session ended while something loaded; back calls f when it is there again and returns how to stop. */
  signedOut?: (error: unknown) => boolean;
  back?: (f: () => void) => () => void;
};

let now: Host = {};
/** Says where the data comes from; called again it adds to what was said. */
export function configure(h: Host) { now = { ...now, ...h }; }
export const host = (): Host => now;
/** What only one part asks for, under its own name ("dashboards:query"). */
export const ask = <T,>(name: `${string}:${string}`): T | undefined => now[name] as T | undefined;

export class NotConnected extends Error {
  constructor(what: string) { super(`Nothing was configured for ${what}`); }
}
