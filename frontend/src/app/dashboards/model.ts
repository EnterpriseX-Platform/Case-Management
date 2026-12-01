// Dashboard types shared by the list and the builder.
export type Rule = { field: string; op: string; value?: string };
export type Measure = { label: string; agg: string; field?: string; where?: Rule[] };
export type Widget = {
  id?: string; type: string; title: string; w: number; source?: string; measures?: Measure[]; groupBy?: string; splitBy?: string;
  where?: Rule[]; chart?: string; limit?: number; text?: string; compare?: boolean;
  pos?: Pos; queries?: { ref: string; expr: string; legend?: string; hide?: boolean; source?: string }[]; viz?: string; options?: Record<string, any>;
  transform?: Record<string, any>[]; links?: { title: string; url: string }[]; repeat?: string; row?: boolean; collapsed?: boolean;
};
export type Pos = { x: number; y: number; w: number; h: number };
export type DashVar = { name: string; label?: string; type: string; query?: string; options?: string[]; multi?: boolean; includeAll?: boolean; default?: string[]; hidden?: boolean };
export type Annotation = { name: string; query: string; color?: string; text?: string; hidden?: boolean };
export type Dash = {
  id?: string; name: string; owner?: string; roles?: string[]; days?: number; process?: string; where?: Rule[]; widgets: Widget[]; refresh?: number; updatedAt?: string;
  from?: string; to?: string; variables?: DashVar[]; annotations?: Annotation[]; folder?: string; report?: Report;
};
export type Report = { enabled: boolean; every: string; at?: string; weekday?: number; day?: number; emails: string[]; subject?: string; formats?: string[]; lastSent?: string };
export type Result = { columns: string[]; rows: (string | number | null)[][]; note?: string };

export const WIDGET_TYPES = [
  { value: "chart", label: "Bar or line chart" }, { value: "figures", label: "Key figures table" }, { value: "pivot", label: "Pivot (rows × columns)" },
  { value: "cases", label: "Table of cases" }, { value: "work", label: "Table of open work" }, { value: "sla", label: "SLA bar" }, { value: "text", label: "Text" },
];
export const AGGS = [
  { value: "count", label: "Count" }, { value: "sum", label: "Sum" }, { value: "avg", label: "Average" }, { value: "median", label: "Median" },
  { value: "p90", label: "90th percentile" }, { value: "min", label: "Minimum" }, { value: "max", label: "Maximum" },
];

export function starterDashboard(): Dash {
  return {
    name: "New dashboard", days: 30, refresh: 300, widgets: [
      { type: "figures", title: "Key figures", w: 4, compare: true, measures: [
        { label: "Opened", agg: "count" },
        { label: "Closed", agg: "count", where: [{ field: "status", op: "eq", value: "completed" }] },
        { label: "Open now", agg: "count", where: [{ field: "status", op: "eq", value: "running" }] },
        { label: "Median days to close", agg: "median", field: "cycleDays" },
      ] },
      { type: "chart", title: "Opened per week", w: 8, groupBy: "created.week", chart: "bars", measures: [{ label: "Opened", agg: "count" }] },
      { type: "sla", title: "Open work against SLA", w: 6 },
      { type: "work", title: "Overdue work", w: 6, limit: 10, where: [{ field: "sla", op: "eq", value: "Overdue" }] },
    ],
  };
}
