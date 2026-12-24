// What the blocks ask the system around them for, and what it answers.
import type { Text } from "@lowcode/core/text";

/** Numbers are always text: one in a browser loses digits. */
export type Cell = string | boolean | null;
export type Column = { key: string; label: Text; type: "text" | "number" | "money" | "date" | "time" | "yesno" | "choice"; decimals?: number | null; unit?: string; options?: { value: string; label: Text }[]; exact?: boolean; zone?: boolean; max?: number; personal?: boolean };
export type Input = { column: string; needed?: boolean; help?: Text; min?: string; max?: string };
export type Op = {
  /** "<table>.<operation>" */ op: string; does: "list" | "open" | "add" | "change" | "remove"; name: Text; state: "ready" | "waits" | "off";
  columns?: string[]; inputs?: Input[]; find?: boolean; filter?: string[]; sort?: string[]; first?: { column: string; desc?: boolean }; /** most rows on a page */ size?: number;
};
export type Table = { key: string; name: Text; /** the system it stands in */ system: Text; title?: string; columns: Column[]; ops: Op[] };
export type OpenWrite = { request: string; op: string; at: string; state: string };
export type AboutAnswer = { release: number; preview: boolean; tables: Table[]; /** writes of this person without a certain end */ open: OpenWrite[] };

export type FieldFault = { column: string; code: string; args?: Record<string, string> };
/** What every answer may carry when it is not a good one. */
export type Outcome = { outcome: string; at?: string; code?: string; args?: Record<string, string>; reference?: string; until?: string };
export type Row = { ref: string; seen?: string; title: string; cells: Record<string, Cell> };
export type ReadAnswer = Outcome & {
  /** a list */ columns?: string[]; rows?: { ref: string; title: string; cells: Cell[] }[]; page?: number; size?: number; more?: boolean; total?: { n: number; how: "exact" | "over" | "unknown" };
  /** one record */ row?: Row;
};
export type RunAnswer = Outcome & { row?: Row | null; again?: boolean; fields?: FieldFault[]; /** changed: as it stands there */ now?: Row | null; columns?: string[]; request?: string; state?: string };

/** configure({ "data:about": …, "data:read": …, "data:run": … }) */
export type About = (as?: string) => Promise<AboutAnswer>;
export type Read = (op: string, how: "rows" | "row", body: object) => Promise<ReadAnswer>;
export type Run = {
  run: (op: string, body: object) => Promise<RunAnswer>;
  look: (request: string) => Promise<Outcome>;
  settle: (request: string, saved: boolean) => Promise<Outcome>;
};
