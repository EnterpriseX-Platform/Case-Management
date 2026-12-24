import type { Report, Rule } from "@lowcode/dashboards/model";
import type { Ask, Block, Head, Value } from "./doc";

export type ReportTemplate = {
  id?: string; /** the name definitions use for it */ key?: string; name: string; description?: string; owner?: string; roles?: string[];
  process?: string; where?: Rule[]; from?: string; to?: string; dateField?: string;
  columns: string[]; groupBy?: string; totals?: string[]; schedule?: Report; updatedAt?: string; rev?: number;
  /** "document": written from blocks (doc.ts), with a draft beside what people see */
  kind?: string; blocks?: Block[]; values?: Value[]; ask?: Ask[]; head?: Head; lang?: string; wide?: boolean; live?: number; draft?: ReportTemplate;
};
export type ReportGroup = { key: string; count: number; sums: (number | null)[]; rows: unknown[][]; /** the case of each row */ ids?: string[] };
export type ReportRun = {
  name: string; from: string; to: string; groupBy?: string; groupLabel?: string; columns: string[]; /** what each column holds */ keys?: string[]; totals: string[]; /** the column each of them adds up */ totalAt?: number[];
  /** of the columns, by place: which hold amounts, and the decimals that were set */ money?: Record<number, boolean>; decimals?: Record<number, number>;
  groups: ReportGroup[]; count: number; sums: (number | null)[]; note?: string;
};

/** What the numbers of a column are, for fieldValue. */
export const numberOf = (run: Pick<ReportRun, "money" | "decimals">, col: number) => ({ type: run.money?.[col] ? "money" : "number", decimals: run.decimals?.[col] });

export const GROUPS = [
  { value: "", label: "No grouping" }, { value: "created", label: "Day it was opened" }, { value: "closed", label: "Day it was closed" },
  { value: "caseType", label: "Case type" }, { value: "stage", label: "Stage" }, { value: "status", label: "Status" }, { value: "assignee", label: "Assignee" }, { value: "fiscalYear", label: "Budget year of the case" },
];

export const PERIODS = [
  { value: "now-1d", label: "Last 24 hours" }, { value: "now-7d", label: "Last 7 days" }, { value: "now-30d", label: "Last 30 days" },
  { value: "now-3M", label: "Last 3 months" }, { value: "now-1y", label: "Last 12 months" },
];

export const newTemplate = (): ReportTemplate => ({ name: "New report", columns: ["number", "title", "stage", "status", "createdAt", "assignee"], groupBy: "created.day", from: "now-7d" });
