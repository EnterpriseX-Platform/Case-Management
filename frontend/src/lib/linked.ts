// Linked tables of an app: tables and paths of systems outside, as
// backend/internal/store/linked.go keeps them.
import type { Text } from "@lowcode/core/text";

export type Need = { key: string; kind: "postgres" | "rest"; name: Text; about?: string };
export type Linked = {
  key: string; name: Text; need: string; /** "public.loans" | "/loans" */ object: string; columns: LinkedColumn[];
  /** columns that tell one row from all others */ id?: string[]; /** the column that names a row for people */ title?: string;
  rows: RowRule[]; ops: LinkedOp[]; /** who shaped it since the release in use; the server alone sets it */ hands?: string[];
};
export type LinkedType = "text" | "number" | "money" | "date" | "time" | "yesno" | "choice";
export type LinkedColumn = {
  key: string; /** the name over there, or the way into JSON */ at: string[]; label: Text; type: LinkedType; decimals?: number; unit?: string;
  options?: { value: string; label: Text }[]; personal?: boolean; /** roles of the app; none = everybody who may see the row */ see?: string[]; found: Found;
};
/** What the other side said when the table was linked. */
export type Found = {
  type: string; /** more digits than a number here holds */ exact?: boolean; /** a time that knows its zone */ zone?: boolean; /** characters */ max?: number;
  /** must be given when a row is added */ needed?: boolean; /** the other side fills it in */ filled?: boolean;
};
export type RowRule = { roles: string[]; all?: boolean; where?: RowTest[] };
export type RowTest = { column: string; op: "eq" | "ne" | "in" | "gt" | "gte" | "lt" | "lte" | "contains" | "empty" | "filled"; values?: string[]; /** instead of values: who asks, their unit, today */ from?: string };
export type LinkedOp = {
  key: string; does: "list" | "open" | "add" | "change" | "remove"; name: Text; /** none = nobody; "*" = whoever holds a role of the app */ roles: string[];
  columns?: string[]; inputs?: LinkedInput[]; /** always written */ set?: LinkedSet[]; where?: RowTest[];
  find?: string[]; filter?: string[]; sort?: string[]; first?: { column: string; desc?: boolean }; rest?: RestCall;
};
export type LinkedInput = { column: string; needed?: boolean; help: Text; min?: string; max?: string };
export type LinkedSet = { column: string; value?: string; from?: string };
export type RestCall = {
  method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE"; path: string; params?: RestParam[]; rows?: string[]; one?: string[]; total?: string[];
  paging?: "" | "page" | "offset"; firstPage?: number; into?: string[]; whole?: boolean; etag?: boolean; once?: string; good?: number[];
  yes?: { at: string[]; is: string[] }; why?: { list: string[]; name?: string[] };
};
export type RestParam = { name: string; take: "page" | "size" | "offset" | "q" | "sort" | "direction" | "is" | "from" | "to" | "fixed"; column?: string; many?: boolean; value?: string };

/** Numbers are always text: one in a browser loses digits. */
export type Cell = string | boolean | null;

/** What the blocks records, record and action are set to; operations as "<table>.<operation>". */
export type LinkedBlock = {
  /** records: a list; record: the open; action: a remove, or a change without inputs */ op?: string;
  columns?: string[]; size?: 10 | 20 | 50; filters?: string[];
  open?: { page: string }; add?: string; addPage?: string; save?: string; remove?: string;
  acts?: { op: string; label?: Text; tone?: string; ask?: Text }[];
  label?: Text; ask?: Text; after?: { go: "stay" | "back" | "page"; page?: string };
};
