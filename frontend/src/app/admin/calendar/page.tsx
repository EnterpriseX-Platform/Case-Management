"use client";
// Business calendar: SLA durations count working time only.
import DateInput from "@lowcode/ui/DateInput";
import HolidayPaste from "@/components/HolidayPaste";
import { addDays, dropDay } from "@/lib/holidays";
import { say } from "@/lib/say";
import { useEffect, useState } from "react";
import { api, Calendar } from "@/lib/api";
import { locale, t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { Toggle } from "@lowcode/ui/Toggle";
import Nothing from "@/components/Nothing";
import { Err, Field, Page } from "@/components/ui";

const DAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];

export default function CalendarPage() {
  const { data } = useLoad(() => api.get<{ calendar: Calendar }>("/api/settings"));
  const [c, setC] = useState<Calendar>({ enabled: false, days: [1, 2, 3, 4, 5], start: "08:30", end: "16:30", holidays: [], tz: "Asia/Bangkok" });
  const [hol, setHol] = useState("");
  const [name, setName] = useState("");
  const [many, setMany] = useState(false);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  useEffect(() => { if (data?.calendar?.days?.length) setC({ ...data.calendar, holidays: data.calendar.holidays ?? [] }); }, [data]);
  const save = () => api.put("/api/settings", { calendar: c }).then(() => { setMsg(t("Saved")); setE(undefined); }).catch((x) => setE(say(x.message)));
  return (
    <Page title={t("Business calendar")} actions={<button className="btn" onClick={save}>{t("Save")}</button>}>
      <Err e={e} />{msg && <div className="ok">{msg}</div>}
      <div className="cal-2">
      <section className="card">
        <h3>{t("Working time")}</h3>
        <Toggle label={t("Count SLAs in working time")} on={c.enabled} set={(on) => setC({ ...c, enabled: on })} />
        <p className="small muted">{t(c.enabled ? "Nights, days off and holidays do not count towards a due time." : "Every hour counts towards a due time, also at night and on holidays.")}</p>
        <div className="fld" role="group" aria-label={t("Working days")}><span className="fld-l">{t("Working days")}</span>
          <div className="cal-d">{DAYS.map((d, i) => (
            <button key={d} type="button" aria-pressed={c.days.includes(i)} className={c.days.includes(i) ? "on" : ""} onClick={() => setC({ ...c, days: c.days.includes(i) ? c.days.filter((x) => x !== i) : [...c.days, i].sort() })}>{t(d)}</button>
          ))}</div></div>
        <div className="row2">
          <Field label={t("Opens")}><input type="time" value={c.start} onChange={(x) => setC({ ...c, start: x.target.value })} /></Field>
          <Field label={t("Closes")}><input type="time" value={c.end} onChange={(x) => setC({ ...c, end: x.target.value })} /></Field>
        </div>
        <details className="cal-m"><summary>{t("More")}</summary><div className="row2">
          <Field label={t("Year offset in case numbers")}><input inputMode="numeric" className="num" value={c.yearOffset ?? 0} onChange={(x) => setC({ ...c, yearOffset: Number(x.target.value.replace(/\D/g, "")) || 0 })} /></Field>
          <Field label={t("Time zone")}><input className="mono" value={c.tz ?? ""} onChange={(x) => setC({ ...c, tz: x.target.value })} /></Field></div></details>
      </section>
      <section className="card">
        <h3>{t("Holidays")}{!!c.holidays?.length && ` (${c.holidays.length})`}</h3>
        <form className="cal-add" onSubmit={(x) => { x.preventDefault(); if (!hol) return; setC(addDays(c, [{ date: hol, name: name.trim() }])); setHol(""); setName(""); }}>
          <Field label={t("Date")}><DateInput label={t("Date")} value={hol} onChange={setHol} /></Field>
          <Field label={t("Name of the holiday")}><input value={name} onChange={(x) => setName(x.target.value)} /></Field>
          <button className="btn-s" disabled={!hol}>{t("Add")}</button>
        </form>
        {c.holidays?.length ? <><table className="tbl mt"><tbody>{c.holidays.map((h) => (
          <tr key={h}><td className="nw">{new Date(h).toLocaleDateString(locale(), { weekday: "short", day: "numeric", month: "short", year: "numeric" })}</td><td>{c.holidayNames?.[h]}</td>
            <td className="r"><button className="link danger" aria-label={`${t("Remove")} ${c.holidayNames?.[h] ?? h}`} onClick={() => setC(dropDay(c, h))}>{t("Remove")}</button></td></tr>
        ))}</tbody></table><div className="bar"><button type="button" className="btn-s" onClick={() => setMany(true)}>{t("Add many holidays")}</button></div></>
          : <Nothing small level={3} title={t("No holiday yet")} actions={<button type="button" className="btn-o" onClick={() => setMany(true)}>{t("Add many holidays")}</button>}>{t("Add the holidays of the year, one by one or the whole list at once.")}</Nothing>}
      </section>
      </div>
      {many && <HolidayPaste have={c.holidays ?? []} onClose={() => setMany(false)} onAdd={(r) => { setC(addDays(c, r)); setMany(false); setMsg(t("Added to the list. Press Save to keep it.")); }} />}
    </Page>
  );
}
