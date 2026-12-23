"use client";
// The register of lists, and the questions a field asks a list. Names of
// entries are asked for together and remembered: a table may hold hundreds.
import { useEffect, useMemo, useState } from "react";
import type { Field } from "./types";
import { host, type Answer, type Ask, type ChoiceList } from "./host";
import { type Choice, codesOf } from "./choice";
import { useOutside } from "./outside";
import { useLoad } from "./useLoad";

export type { Ask, Answer, ChoiceList, ColType, ListColumn } from "./host";

export type Option = { value: string; label: string; hint?: string };
const NOTHING: Answer = { items: [] };
export const askList = (list: string, q: Ask, outside: boolean): Promise<Answer> => host().lists?.ask(list, q, outside) ?? Promise.resolve(NOTHING);

/** The lists a builder can choose from. */
export function useLists(on = true) {
  const { data, error } = useLoad(() => Promise.resolve((on && host().lists?.all()) || []), [on]);
  return { lists: data, error };
}
export const listOptions = (ls?: ChoiceList[]): Option[] => (ls ?? []).map((l) => ({ value: l.key, label: l.name, hint: String(l.count) }));

// ---- names of entries
const names = new Map<string, Map<string, string>>();
const wanted = new Map<string, Set<string>>();
const told = new Set<() => void>();
const book = (list: string) => names.get(list) ?? names.set(list, new Map()).get(list)!;
export const remember = (list: string, cs?: Choice[]) => cs?.forEach((c) => book(list).set(c.code, c.label));

function want(list: string, codes: string[], outside: boolean) {
  const know = book(list), miss = codes.filter((c) => !know.has(c));
  if (!miss.length) return;
  miss.forEach((c) => know.set(c, "")); // asked for once
  const w = wanted.get(list);
  if (w) { miss.forEach((c) => w.add(c)); return; }
  wanted.set(list, new Set(miss));
  setTimeout(() => { // every cell of the table has said what it holds by then
    const all = [...wanted.get(list)!];
    wanted.delete(list);
    askList(list, { codes: all, limit: -1 }, outside).then((r) => { remember(list, r.known); told.forEach((f) => f()); }).catch(() => all.forEach((c) => know.delete(c)));
  }, 20);
}

/** The name of a code for a sentence; the code itself until it is known. */
export function nameNow(list: string, code: string): string { want(list, [code], false); return book(list).get(code) || code; }

/** The name of a code: the one the case kept, the one the list has, or the code itself (written by hand). */
export function useNames(f: Pick<Field, "from" | "options">, codes: string[]): (code: string) => string {
  const outside = !!useOutside(), [, again] = useState(0), list = f.from?.list;
  const kept = (c: string) => f.options?.find((o) => o.value === c)?.label;
  const miss = codes.filter((c) => !kept(c)).join("\n");
  useEffect(() => {
    if (!list || !miss) return;
    const f = () => again((n) => n + 1);
    told.add(f);
    want(list, miss.split("\n"), outside);
    return () => { told.delete(f); };
  }, [list, miss, outside]);
  return (c) => kept(c) || (list && book(list).get(c)) || c;
}

/** The columns with the names of what their rows hold, for headings of groups and cells in words. */
export function useNamedColumns(columns: Field[], rows: Record<string, any>[]): Field[] {
  const outside = !!useOutside(), [n, again] = useState(0);
  const held = columns.flatMap((c) => (c.from?.list ? [{ c, list: c.from.list, codes: [...new Set(rows.flatMap((r) => codesOf(r?.[c.key])))] }] : []));
  const ask = held.map((h) => `${h.list}\t${h.codes.join("\t")}`).join("\n");
  useEffect(() => {
    if (!ask) return;
    const f = () => again((x) => x + 1);
    told.add(f);
    ask.split("\n").forEach((x) => { const [list, ...codes] = x.split("\t"); want(list, codes.filter(Boolean), outside); });
    return () => { told.delete(f); };
  }, [ask, outside]);
  return useMemo(() => (held.length ? columns.map((c) => {
    const h = held.find((x) => x.c === c), kept = c.options ?? [];
    return h ? { ...c, options: [...kept, ...h.codes.filter((x) => !kept.some((o) => o.value === x)).map((x) => ({ value: x, label: book(h.list).get(x) || x }))] } : c;
  }) : columns), [columns, ask, n]); // eslint-disable-line react-hooks/exhaustive-deps
}

/** The entries that pasted words mean, by name or code, for each column that takes its choices from a list. */
export async function pastedNames(columns: Field[], words: string[], outside: boolean): Promise<Map<string, Option[]>> {
  const out = new Map<string, Option[]>(), names = [...new Set(words.map((w) => w.trim()).filter(Boolean))].slice(0, 2000);
  await Promise.all(columns.filter((c) => c.from?.list).map(async (c) => {
    const r = await askList(c.from!.list, { names, only: c.from!.only, limit: -1 }, outside).catch(() => undefined);
    remember(c.from!.list, r?.known);
    out.set(c.key, (r?.known ?? []).map((x) => ({ value: x.code, label: x.label })));
  }));
  return out;
}

/** The choices that fit what was typed; asked for a moment after the last letter. */
export function useChoices(list: string | undefined, ask: Ask, on: boolean) {
  const outside = !!useOutside(), key = JSON.stringify(ask);
  const [got, set] = useState<{ key: string; list?: string; r: Answer }>();
  const [error, setE] = useState<string>();
  useEffect(() => {
    if (!on || !list) return;
    let old = false;
    const id = setTimeout(() => askList(list, JSON.parse(key), outside)
      .then((r) => { if (old) return; remember(list, r.items); set({ key, list, r }); setE(undefined); })
      .catch((x) => { if (!old) setE(x.message); }), ask.q ? 180 : 0);
    return () => { old = true; clearTimeout(id); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [list, key, on, outside]);
  const mine = got && got.list === list ? got.r : undefined;
  return { items: mine?.items ?? [], more: !!mine?.more, busy: on && !error && got?.key !== key, error };
}
