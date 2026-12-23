import type { Report, Rule } from "../model";

export type ReportTemplate = {
  id?: string; name: string; description?: string; owner?: string; roles?: string[];
  process?: string; where?: Rule[]; from?: string; to?: string; dateField?: string;
  columns: string[]; groupBy?: string; totals?: string[]; schedule?: Report; updatedAt?: string;
};
export type ReportGroup = { key: string; count: number; sums: (number | null)[]; rows: unknown[][]; /** the case of each row */ ids?: string[] };
export type ReportRun = {
  name: string; from: string; to: string; groupBy?: string; groupLabel?: string; columns: string[]; /** what each column holds */ keys?: string[]; totals: string[];
  groups: ReportGroup[]; count: number; sums: (number | null)[]; note?: string;
};

export const GROUPS = [
  { value: "", label: "No grouping" }, { value: "created", label: "Day it was opened" }, { value: "closed", label: "Day it was closed" },
  { value: "caseType", label: "Case type" }, { value: "stage", label: "Stage" }, { value: "status", label: "Status" }, { value: "assignee", label: "Assignee" }, { value: "fiscalYear", label: "Budget year of the case" },
];

export const PERIODS = [
  { value: "now-1d", label: "Last 24 hours" }, { value: "now-7d", label: "Last 7 days" }, { value: "now-30d", label: "Last 30 days" },
  { value: "now-3M", label: "Last 3 months" }, { value: "now-1y", label: "Last 12 months" },
];

export const newTemplate = (): ReportTemplate => ({ name: "New report", columns: ["number", "title", "stage", "status", "createdAt", "assignee"], groupBy: "created.day", from: "now-7d" });
