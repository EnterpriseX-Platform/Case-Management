// A refusal of the server in the language of the screen, without its kind.
import { t } from "./i18n.ts";
import { listError } from "./listerrors.ts";
import { whyText } from "./problems.ts";

// refusals with a name or a number inside
const PATTERNS: [RegExp, string][] = [
  [/^(.+): case (\S+) has the same text already$/, "{1}: case {2} has the same text already"],
  [/^(.+): another case has the same text already$/, "{1}: another case has the same text already"],
  [/^answer this first: (.+)$/, "answer this first: {1}"],
  [/^rule (\d+): the amount ends before it begins$/, "rule {1}: the amount ends before it begins"],
  [/^(.+): only a text field outside tables is compared with other cases$/, "{1}: only a text field outside tables is compared with other cases"],
  [/^(.+): choose the case type and the question to compare with$/, "{1}: choose the case type and the question to compare with"],
];

export const said = (e: unknown): string => {
  const m = String((e as { message?: string } | undefined)?.message ?? e ?? "").replace(/^(conflict|forbidden|invalid request): /, "");
  for (const [re, text] of PATTERNS) { const x = re.exec(m); if (x) return t(text).replace(/\{(\d)\}/g, (_, i) => x[Number(i)] ?? ""); }
  const list = listError(m);
  if (list !== m) return list;
  const i = m.indexOf(": "); // "Round name: what is wrong with it"
  const all = whyText(m);
  return all !== m || i < 0 ? all : `${m.slice(0, i)}: ${whyText(m.slice(i + 2))}`;
};
