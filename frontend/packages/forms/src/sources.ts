// What only forms ask of the system around, besides what every part may ask
// (core/host.ts). Give it as configure({ "forms:parts": …, "forms:similar": … }).
import { ask } from "@lowcode/core/host";
import type { DataFieldDef, Field } from "@lowcode/core/types";

export type FormPart = { key: string; name: string; fields: Field[]; by?: string; at?: string };
export type SimilarCase = { id?: string; number: string; name: string; title?: string; organization?: string; year?: number; status?: string; percent: number; exact?: boolean };
export type SimilarField = { field: string; label: string; text: string; cases: SimilarCase[] };

/** Sections kept to be used again in other forms. */
export type Parts = { all: () => Promise<FormPart[]>; keep: (key: string, p: { name: string; fields: Field[] }) => Promise<unknown>; drop: (key: string) => Promise<unknown>;
  /** what is wrong with a key for a new one, in words; without it only what is there already is refused */ wrong?: (key: string, taken: string[]) => string | undefined };
/** Answers of other records that look alike. */
export type Similar = { like: (work: string, field: string, text: string) => Promise<SimilarCase[]>; of: (record: string) => Promise<SimilarField[]>; /** what is asked for in records of a kind */ asks: (kind: string) => Promise<DataFieldDef[]> };
/** Marks a point to correct as dealt with. */
export type Tick = (work: string, point: string, done: boolean) => Promise<unknown>;

export const partsOf = () => ask<Parts>("forms:parts");
export const similarOf = () => ask<Similar>("forms:similar");
export const tickOf = () => ask<Tick>("forms:tick");
/** What records of a kind hold, to link fields to; inUse: of the version in use, not of the newest draft. */
export type CaseData = (kind: string, inUse?: boolean) => Promise<DataFieldDef[]>;
export const caseData: CaseData = (kind, inUse) => ask<CaseData>("forms:data")?.(kind, inUse) ?? Promise.resolve([]);
