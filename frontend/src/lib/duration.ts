// Times are kept as ISO-8601 (P3D, PT4H) and chosen as a number and a unit.
export type Unit = "M" | "H" | "D" | "W";
export const UNITS: { value: Unit; label: string }[] = [{ value: "M", label: "minutes" }, { value: "H", label: "hours" }, { value: "D", label: "days" }, { value: "W", label: "weeks" }];

export function durParts(iso?: string): { n: number; unit: Unit } | undefined {
  const m = /^P(?:(\d+)([DW])|T(\d+)([HM]))$/.exec(iso ?? "");
  return m ? { n: Number(m[1] ?? m[3]), unit: (m[2] ?? m[4]) as Unit } : undefined;
}
export const makeDur = (n: number, unit: Unit) => (unit === "D" || unit === "W" ? `P${n}${unit}` : `PT${n}${unit}`);
