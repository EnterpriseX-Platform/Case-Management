// The list of holidays of the calendar: days, and the names of some of them.
export type Days = { holidays?: string[]; holidayNames?: Record<string, string> };
export type HolidayRow = { line: number; date?: string; name?: string; problem?: string; text?: string };

export function addDays<T extends Days>(c: T, rows: { date?: string; name?: string }[]): T {
  const names = { ...c.holidayNames };
  for (const r of rows) if (r.date && r.name) names[r.date] = r.name;
  return { ...c, holidays: [...new Set([...(c.holidays ?? []), ...rows.flatMap((r) => (r.date ? [r.date] : []))])].sort(), holidayNames: names };
}

export function dropDay<T extends Days>(c: T, day: string): T {
  const names = { ...c.holidayNames };
  delete names[day];
  return { ...c, holidays: (c.holidays ?? []).filter((x) => x !== day), holidayNames: names };
}
