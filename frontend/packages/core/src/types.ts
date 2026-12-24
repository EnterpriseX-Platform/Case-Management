// The shapes the parts share: fields of a form, conditions, files. They are
// what a system keeps (as JSON) and what the parts read and write.
import type { Text } from "./text";

export type Named = { key: string; name: string };
/** An entry of the register of purposes a person consents to. */
export type Purpose = { key: string; name: Text; text: Text; basis: string; law?: string; recipients?: string; abroad?: string; keep?: string; onWithdraw?: string; no: number; off?: boolean; at: string };
/** Fields of the data that forms, conditions and figures are about. */
export type DataModel = { data: DataFieldDef[] };
/** A question whose answers give points. */
export type ScoreOption = { value: string; label: string; points: number; /** this answer needs a detail, or a file */ detail?: boolean; file?: boolean };
export type Question = { key: string; label: string; help?: string; options: ScoreOption[]; /** least points of this question */ pass?: number; /** what to do when it is not reached */ advice?: string };
export type FileMeta = {
  id: string; caseId?: string; name: string; contentType: string; size: number; sha256: string; storage: string;
  doc?: string; no?: number; class?: "" | "public" | "confidential"; scan?: "" | "pending" | "clean" | "infected";
  uploadedBy: string; uploadedAt: string; deleted?: boolean; deletedBy?: string; deletedAt?: string; deleteReason?: string;
};
/** Value of a form "file" field: one entry per uploaded file. */
export type FileRef = { id: string; name: string; size: number };
export type FileLimits = { maxBytes: number; types: string[]; storage: string; encrypted?: boolean; scanned?: boolean };
export type CondRule = {
  field: string; op: "eq" | "ne" | "gt" | "gte" | "lt" | "lte" | "empty" | "filled" | "has"; value?: string;
  other?: string;            // compared with another field instead of a value
  kind?: "date" | "text";    // how two fields are compared (numbers when not set); "text" with a value: a code, never a number
};
/** A condition built without code: rules joined by AND (or OR when any). */
export type Cond = { any?: boolean; rules: CondRule[] };
/** Which entries of a list a field offers, and what a choice fills in: column of the entry -> field. */
export type ChoiceFrom = { list: string; within?: string; only?: string[]; fill?: Record<string, string> };
export type Field = {
  key: string; label: string; type: string; required?: boolean; min?: number; max?: number;
  same?: boolean;              // it shows and changes the value of a question elsewhere, on purpose
  sample?: boolean;            // its label is still the one it was made with
  notBefore?: string; notAfter?: string; // type "date": "today", a day, or "=key" of another date
  options?: Choice[]; visibleIf?: string; readOnly?: boolean; width?: number;
  columns?: Field[]; source?: string; help?: string;
  from?: ChoiceFrom;           // the choices are entries of a list
  other?: boolean;             // something not among the choices is accepted
  first?: string;              // first value: "person.name", "org.attr:region", "case.number", "case.data:field"
  calc?: string;               // worked out from other fields, never typed
  process?: string;            // type "case": the app whose cases can be chosen
  purpose?: string;            // type "consent": what is agreed to (register of purposes)
  copy?: Record<string, string>; // type "case": field of the chosen case -> field of this form
  total?: boolean;             // table column: its sum is shown under the table
  decimals?: number;           // of a number, 0-6 (as typed when not set)
  unit?: string;               // written after a number
  fixedRows?: boolean;         // table: rows come from the case, none added or removed
  text?: string; image?: FileRef; alt?: string; files?: FileRef[]; // type "note": a text between the questions
  accept?: string[]; maxMB?: number; example?: FileRef; // type "file": kinds (lib/filekinds.ts), largest size, a file to look at; max: how many
  questions?: Question[]; passTotal?: number; advice?: string; // type "score": questions whose answers give points (lib/score.ts)
  rowNo?: boolean;             // table: the rows are numbered
  groupBy?: string;            // table: the column whose values put the rows in groups
  start?: StartRow[];          // table: the rows it begins with
  widthMd?: number;            // width on tablets (default as on a computer)
  widthSm?: number;            // width on phones (default full)
  show?: Cond;                 // shown only when (compiled into visibleIf for the server)
  lock?: Cond;                 // read-only when
  lockIf?: string;             // the same for the server
  minLen?: number; maxLen?: number; pattern?: string; message?: string;
  default?: string;            // "today" for dates, or a literal
  page?: string;               // page key (forms with pages)
  similar?: SimilarRule;       // text: compared with the answers in other cases
};
/** A row a table begins with: it may have to stay, and some of its cells may not change. */
export type StartRow = { id: string; cells: Record<string, any>; keep?: boolean; lock?: string[] };
export type SimilarRule = { percent?: number; sameOrg?: boolean; sameYear?: boolean; exact?: "refuse"; with?: { process: string; field: string }[] };
export type FormPage = { key: string; title: string; skip?: Cond; skipIf?: string };
export type Form = { id?: string; key: string; name: string; version?: number; schema: Schema };
export type Schema = { fields: Field[]; pages?: FormPage[]; /** lines to sign on the printed form */ sign?: SignLine[]; /** how it is laid out; not said: as the look of the app has it */ layout?: "sections" | "steps" | "aside" };
export type SignLine = { label: string; /** the field with the name of who signs */ field?: string };
export type Choice = { value: string; label: string; color?: string; /** still the words it was made with */ sample?: boolean };
export type DataFieldDef = {
  key: string; label: string; /** where people read English */ labelEn?: string; type: string; required?: boolean; requiredIn?: string[];
  from?: ChoiceFrom; other?: boolean;
  /** the form whose question this is: type and choices are changed there */ form?: string; /** its name was given here, not on the form */ named?: boolean;
  options?: Choice[]; columns?: DataFieldDef[]; rowNo?: boolean; groupBy?: string; accept?: string[]; maxMB?: number; calc?: string; min?: number; max?: number; decimals?: number; unit?: string; unitEn?: string; total?: boolean; readOnly?: boolean; searchable?: boolean; personal?: "personal" | "sensitive"; purpose?: string; summary?: boolean; help?: string; caseOrganization?: boolean;
};
export type DataRuleDef = { when?: string; check: string; message: string };
/** An earlier step the work can be sent back to, and who did it. */
export type BackStep = { node: string; name: string; person?: string; who?: string; /** its questions, to mark what must be changed */ fields?: DataFieldDef[] };
