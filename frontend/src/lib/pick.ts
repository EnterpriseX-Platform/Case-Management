// Which version of a micro app a new case runs on: rules, the first that fits.
import type { Text } from "@lowcode/core/text";
import { fieldValue } from "@lowcode/core/format";
import { fiscal, t } from "./i18n.ts";

export type PickRule = { value?: string; year?: number; min?: number; max?: number; versionId: string; versionNo?: number };
export type PartPick = { on: boolean; kind?: string; amount?: string; rules: PickRule[] };
export type PickQuestion = { key: string; label: string; options?: { value: string; label: string }[] };
export type PickAsk = { kind?: PickQuestion; amount?: PickQuestion; years?: number[]; /** the form gives the case its title: it is not asked before */ titled?: boolean;
  /** the kinds of request to choose from */ offers?: OfferCard[]; /** there are such kinds; none in offers: none this person may open */ offered?: boolean; /** a case can begin from an earlier one */ again?: boolean };
/** One kind of request: the case begins with vars; sent: how many the person's organisation sent in. */
export type OfferCard = { key: string; label: Text; text?: Text; tag?: Text; /** the word on its link */ go?: Text; vars?: Record<string, unknown>; round?: string; /** its round is not open */ shut?: boolean; sent: number };
/** What the page would still ask after an offer is chosen: with nothing left the case opens at once. */
export const needsMore = (ask: PickAsk, o: OfferCard, asksYear: boolean): boolean =>
  asksYear || !!ask.again || !!ask.years?.length || (!!ask.kind && !o.vars?.[ask.kind.key]) || (!!ask.amount && o.vars?.[ask.amount.key] === undefined);

/** Every version the cases of a part can run on, its own first. */
export const versionsOf = (p: { versionId: string; pick?: PartPick }): string[] =>
  Array.from(new Set([p.versionId, ...(p.pick?.on ? (p.pick.rules ?? []).map((r) => r.versionId) : [])])).filter(Boolean);

export const saysNothing = (r: PickRule) => !r.value && !r.year && r.min === undefined && r.max === undefined;

/** A rule in words, for screen readers and the summary. asked: the question about the amount, money or a number. */
export function ruleText(r: PickRule, options: { value: string; label: string }[] = [], asked: { type?: string; decimals?: number; unit?: string } = { type: "money" }): string {
  const n = (x: number) => fieldValue(x, asked);
  const amount = r.min !== undefined && r.max !== undefined ? `${n(r.min)} - ${n(r.max)}` : r.min !== undefined ? `${t("from")} ${n(r.min)}` : r.max !== undefined ? `${t("at most")} ${n(r.max)}` : "";
  return [r.value && (options.find((o) => o.value === r.value)?.label ?? r.value), r.year && `${t("Year")} ${fiscal(r.year)}`, amount].filter(Boolean).join(", ") || t("Every case");
}

/** What a person still has to say before the case can be opened. */
export function unanswered(ask: PickAsk | undefined, kind: string, amount: string): boolean {
  return !!ask && ((!!ask.kind && !kind) || (!!ask.amount && !isAmount(amount)));
}
export const isAmount = (s: string) => /^\d[\d,]*(\.\d+)?$/.test(s.trim());
export const amountOf = (s: string) => Number(s.replace(/,/g, ""));
/** The answers as they go into the case. */
export const answersOf = (ask: PickAsk | undefined, kind: string, amount: string): Record<string, unknown> | undefined => {
  const out: Record<string, unknown> = {};
  if (ask?.kind && kind) out[ask.kind.key] = kind;
  if (ask?.amount && isAmount(amount)) out[ask.amount.key] = amountOf(amount);
  return Object.keys(out).length ? out : undefined;
};
