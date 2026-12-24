// The work list as the server works it out: a page of it, and the counts over
// all the work one has.
import { api, Work } from "./api";

export type WorkRule = { field: string; op: string; value?: string };
export type WorkRow = { work: Work; /** may be decided with others; may be sent back so */ many?: boolean; back?: boolean; who?: string; data: Record<string, any> | null; /** which of the groups */ group?: number };
export type WorkCounts = { all: number; mine: number; queue: number; late: number; today: number; /** within seven days, today among them */ soon: number };
export type WorkAsk = {
  scope?: string; case?: string; fields?: string[]; filters?: WorkRule[]; q?: string; sortBy?: string; sortDesc?: boolean; groupBy?: string; page?: number; size?: number; /** the counts alone */ only?: boolean;
};
export type WorkPage = { rows: WorkRow[]; total: number; page: number; size: number; counts: WorkCounts; groups?: { count: number }[]; /** what the groups were made by */ groupBy?: string; /** the work before and after, beyond the page */ around: string[] };

export const askWork = (x: WorkAsk) => api.post<WorkPage>("/api/worklist", x);
/** The work due first, without what a list says beside it. */
export const dueFirst = (size: number, scope?: string) => askWork({ scope, sortBy: "due", size }).then((p) => ({ work: p.rows.map((x) => x.work), counts: p.counts }));
export const workCounts = () => askWork({ only: true }).then((p) => p.counts);
