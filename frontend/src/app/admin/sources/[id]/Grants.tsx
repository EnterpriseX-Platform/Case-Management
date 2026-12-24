"use client";
// Which app may use which tables or paths. Nothing is open until it is said here.
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import { t } from "@/lib/i18n";
import type { Grant, Source } from "@/lib/linked";
import { useObjects, withChosen } from "./useObjects";

export default function Grants({ s, set, apps }: { s: Source; set: (p: Partial<Source>) => void; apps: { value: string; label: string }[] }) {
  const open = Array.isArray(s.open) ? s.open : [], put = (i: number, p: Partial<Grant>) => set({ open: open.map((g, j) => (j === i ? { ...g, ...p } : g)) });
  const what = t(s.place.kind === "rest" ? "Paths" : "Tables"), objects = useObjects(s);
  return <section className="card"><h2>{t("Who may use what")}</h2>
    {open.map((g, i) => <div key={i} className="ox-row">
      <Dropdown required a={{ "aria-label": t("App") }} placeholder="App" options={[...apps, ...(g.app && !apps.some((a) => a.value === g.app) ? [{ value: g.app, label: g.app }] : [])]} value={g.app} onChange={(app: string) => put(i, { app })} />
      <Dropdown multiple allowCustom a={{ "aria-label": what }} placeholder={what} options={withChosen(objects.options, g.objects)} server={objects.server} value={g.objects} onChange={(o: string[]) => put(i, { objects: o })} />
      <Toggle label={t("May write")} on={!!g.write} set={(write) => put(i, { write: write || undefined })} />
      <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${apps.find((a) => a.value === g.app)?.label ?? g.app}`} onClick={() => set({ open: open.filter((_, j) => j !== i) })}>×</button>
    </div>)}
    <button type="button" className="link" onClick={() => set({ open: [...open, { app: "", objects: [] }] })}>+ {t("App")}</button>
  </section>;
}
