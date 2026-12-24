"use client";
// The look of the app and of each micro app in it, beside the real pages.
import { useState } from "react";
import { t } from "@/lib/i18n";
import { menuHref, tx } from "@/lib/app";
import { appBase, over } from "@lowcode/look/design";
import { Theme, useTheme } from "@lowcode/look/theme";
import { has, useSession } from "@/lib/useSession";
import Dropdown from "@lowcode/ui/Dropdown";
import { LookPage, LookStudio } from "@lowcode/look/LookStudio";
import { Err } from "@/components/ui";
import { frameOf } from "./frame";
import type { Shared } from "./page";

export function LookTab({ d, c, edit, readOnly, nameOf }: Shared) {
  const { now: _, portal: _p, ...org } = useTheme();
  const me = useSession();
  const [of, setOf] = useState(""); // "" = the whole app, else a case type
  const [e, setE] = useState<string>();
  const parts = c.parts ?? [], part = parts.find((p) => p.process === of);
  const save = (x: Theme) => { const theme = Object.keys(x).length ? x : undefined;
    edit((n) => (part ? { ...n, parts: (n.parts ?? []).map((p) => (p.process === of ? { ...p, theme } : p)) } : { ...n, theme })); };
  const at = `/a/${d.key}`, of1 = part ?? parts[0], sample = (s: string) => `${at}/look?s=${s}${of1 ? `&v=${encodeURIComponent(of1.versionId)}` : ""}`;
  // the pages of this app itself; where it has none of a kind, one with made-up content
  const menu = (c.menu ?? []).filter((m) => !part || m.kind !== "new" || m.ref === of), go = (k: string) => menu.find((m) => m.kind === k && (m.ref || k === "cases")), list = go("list") ?? go("cases"), board = go("dashboard");
  const pages: LookPage[] = [
    { value: `${at}/home`, label: t("First page"), tab: t("Home") }, { value: sample("form"), label: t("a form"), tab: t("Form") },
    { value: list ? at + menuHref(list) : sample("list"), label: t("a list"), tab: t("List") }, { value: board ? at + menuHref(board) : sample("board"), label: t("a dashboard"), tab: t("Dashboard") },
    ...(c.site?.on && !part ? [{ value: `/site/${d.key}`, label: t("Website"), tab: t("Website") }] : []),
    ...menu.filter((m) => m.kind !== "link" && m.kind !== "home" && m !== list && m !== board).map((m) => ({ value: at + menuHref(m), label: tx(m.label) || t("Page") })),
    { value: sample("case"), label: `${t("Example")}: ${t("a case")}` }, ...(list ? [{ value: sample("list"), label: `${t("Example")}: ${t("a list")}` }] : []), ...(board ? [{ value: sample("board"), label: `${t("Example")}: ${t("a dashboard")}` }] : []), { value: sample("parts"), label: `${t("Example")}: ${t("every part")}` },
  ];
  const own = appBase(org), under = over(org, own);
  return <>
    <Err e={e} />
    {parts.length > 1 && <div className="ls-of"><span>{t("Look of")}</span><Dropdown a={{ "aria-label": t("Look of") }} value={of || "*"} options={[{ value: "*", label: t("The whole app") }, ...parts.map((p) => ({ value: p.process, label: nameOf(p.process) + (p.theme ? `, ${t("has its own")}` : "") }))]} onChange={(v) => setOf(v === "*" ? "" : v ?? "")} />
      <span className="small muted">{t(part ? "Only what differs from the app; seen on the forms, work and cases of this micro app." : "On every page of the app. A micro app may differ in some points.")}</span></div>}
    <LookStudio key={of} value={(part ? part.theme : c.theme) ?? {}} base={part ? over(under, c.theme) : under} under={part ? [own, c.theme ?? {}] : [own]} pages={pages} frame={frameOf(d)}
      logo={!part} footer={!part} readOnly={readOnly} me={me?.id} admin={has(me, "cm:admin")} onChange={save} onError={setE} />
  </>;
}
