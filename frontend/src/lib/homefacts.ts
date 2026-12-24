// What the first page of an app says of the work of today; the figures are
// those of the work list (lib/worklist).
export type Facts = { all: number; late: number; today: number };

/** Which sentence stands under the greeting. */
export function saysToday(f: Facts): "late" | "today" | "some" | "none" { return f.late ? "late" : f.today ? "today" : f.all ? "some" : "none"; }
