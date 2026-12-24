// Points given by a group: the same arithmetic as the server
// (engine/score.go), so that a member sees the score while filling it in.
export type Criterion = { key: string; name: string; help?: string; weight: number; min?: number };
export type ScoreRules = {
  criteria?: Criterion[]; /** most points per criterion */ scale?: number; pass?: number; /** from here it passes with conditions */ cond?: number; quorum?: number;
  /** role that confirms the outcome */ chair?: string; passed?: string; conditions?: string; failed?: string; scoreField?: string; outcomeField?: string;
  /** least points per criterion: the marks begin here */ low?: number; /** "table": the criteria under each other with a mark per point */ look?: "table";
  /** what the points mean, one line under the criteria */ legend?: string; /** the word on the button a member sends with */ send?: string;
  /** what the outcome field gets instead of the name, by outcome */ outcomeAs?: Partial<Record<Outcome, string>>;
};
export type Spread = { average: number; low: number; high: number; around: number };
export type Tally = { answered: number; score: Spread; criteria: (Spread & { key: string; under?: boolean })[]; outcome: Outcome };
export type Outcome = "pass" | "conditions" | "fail";
export type ScoreSheet = Omit<ScoreRules, "chair"> & {
  /** this work confirms the outcome */ chairs?: boolean; tally?: Tally; names: Partial<Record<Outcome, string>>;
  rows?: { who: string; at?: string; total: number; scores: Record<string, number>; text?: string; /** question by question beside the points */ said?: { key: string; label: string; text: string }[] }[]; outcome?: Outcome; why?: string; by?: string;
  /** all points by name, only the own ones, or only how it ended */ view?: "all" | "own" | "result";
  /** who has answered reads the others from then on */ after?: boolean; /** who has not answered yet */ waiting?: string[];
};
export type Points = Record<string, number | undefined>;

export const OUTCOMES: Outcome[] = ["pass", "conditions", "fail"];
export const scaleOf = (s: ScoreRules) => s.scale || 100;
export const weights = (s: ScoreRules) => (s.criteria ?? []).reduce((n, c) => n + (c.weight || 0), 0);

/** The score out of 100 of one member; undefined while points are missing. */
export function total(s: ScoreRules, p?: Points): number | undefined {
  const cs = s.criteria ?? [], w = weights(s);
  if (!w || cs.some((c) => typeof p?.[c.key] !== "number")) return undefined;
  return Math.round((cs.reduce((n, c) => n + (p![c.key]! / scaleOf(s)) * c.weight, 0) / w) * 10000) / 100;
}
/** The score out of 100 so far: what is not marked yet counts nothing. */
export const soFar = (s: ScoreRules, p?: Points): number => total(s, Object.fromEntries((s.criteria ?? []).map((c) => [c.key, p?.[c.key] ?? 0]))) ?? 0;
/** The marks one can choose from, when they are few enough to stand beside each other. */
export const marksOf = (s: ScoreRules): number[] | undefined => { const low = s.low ?? 0, max = scaleOf(s); return max <= 10 && Number.isInteger(low) && Number.isInteger(max) ? Array.from({ length: max - low + 1 }, (_, i) => low + i) : undefined; };
/** The rules of the step in one line: pass mark, lowest averages, how many must answer. */
export function rulesLine(s: ScoreRules, of: number, t: (x: string) => string): string {
  const mins = [...new Set((s.criteria ?? []).flatMap((c) => (c.min === undefined ? [] : [c.min])))], put = (x: string, ...v: unknown[]) => v.reduce<string>((y, z) => y.replace("{}", String(z)), t(x));
  return [s.pass && put("To pass: weighted average ≥ {}%", s.pass), s.cond !== undefined && put("With conditions ≥ {}%", s.cond), mins.length === 1 && put("Required criteria average ≥ {}/{}", mins[0], scaleOf(s)),
    !!s.quorum && put("Quorum {}/{} people", s.quorum, of)].filter(Boolean).join(" · ");
}
/** What keeps an answer from being sent, criterion by criterion. */
export const wrongPoints = (s: ScoreRules, p?: Points): string[] =>
  (s.criteria ?? []).filter((c) => { const x = p?.[c.key]; return typeof x !== "number" || Number.isNaN(x) || x < (s.low ?? 0) || x > scaleOf(s); }).map((c) => c.key);

/** What the builder still has to put right. */
export function badRules(s: ScoreRules): string | undefined {
  const cs = s.criteria ?? [];
  if (!cs.length) return "Add at least one criterion";
  if (cs.some((c) => !c.name.trim())) return "Every criterion needs a name";
  if (cs.some((c) => !(c.weight > 0))) return "Every criterion needs a weight above 0";
  if (s.low !== undefined && (s.low < 0 || s.low >= scaleOf(s))) return "The least points must be below the most points";
  if (cs.some((c) => c.min !== undefined && (c.min < (s.low ?? 0) || c.min > scaleOf(s)))) return "The lowest points must fit the most points";
  if (!(s.pass! > 0) || s.pass! > 100) return "The pass mark is between 1 and 100";
  if (s.cond !== undefined && (s.cond < 0 || s.cond >= s.pass!)) return "The mark for passing with conditions must be below the pass mark";
}
