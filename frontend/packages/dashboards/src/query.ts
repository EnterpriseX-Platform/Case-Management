// Figures are worked out by the system around: it gets the panel, the filter of
// the reader and, for the records behind a figure, the place that was pressed.
import { ask, NotConnected } from "@lowcode/core/host";
import type { DashFilter, Place } from "./Drill";
import type { Result, Widget } from "./model";

export type Query = (panel: Widget, filter: DashFilter, drill?: Place) => Promise<Result>;
export const asked: Query = (panel, filter, drill) => ask<Query>("dashboards:query")?.(panel, filter, drill) ?? Promise.reject(new NotConnected("figures"));
