"use client";
// Small true pictures: the page itself, drawn small, with example services
// around it. Used to choose a section or a whole page from.
import { useMemo } from "react";
import type { PageRow, Widget } from "@/lib/api";
import { t } from "@/lib/i18n";
import { makePages, siteTemplates, type PageApp, type PageUse, type SiteTemplate } from "@/lib/sitepages";
import { BASE, over } from "@lowcode/look/design";
import { type Theme, themeVars } from "@lowcode/look/theme";
import { AroundIs, type Around, type Service } from "./around";
import { SectionRow } from "./Sections";

const some = (...x: string[]): Service[] => x.map((title, i) => ({ key: "s" + i, title, href: "#", about: "" }));
/** Services to draw an example with, where there are none yet: those the kind of work usually has. */
export const EXAMPLE: Record<string, Service[]> = {
  agency: some("ขอใบอนุญาตก่อสร้าง", "แจ้งซ่อมถนน", "ชำระภาษีที่ดิน", "เบี้ยยังชีพผู้สูงอายุ", "ขอติดตั้งประปา", "ขอคัดสำเนาเอกสาร", "จองห้องประชุม", "ช่วยเหลือผู้ประสบภัย"),
  grants: some("ทุนวัฒนธรรมท้องถิ่น", "ทุนพัฒนาอาชีพ", "ทุนการศึกษาเยาวชน"), permits: some("ใบอนุญาตร้านอาหาร", "ขึ้นทะเบียนโรงงาน", "รับรองความปลอดภัยอาคาร", "ใบอนุญาตขายยา"),
  complaints: some("ถนนชำรุด", "ไฟฟ้าสาธารณะดับ", "น้ำท่วมขัง", "ขยะตกค้าง", "สัตว์จรจัด", "ขอความช่วยเหลือผู้สูงอายุ"), budget: some("คำของบประมาณประจำปี", "รายงานผลรายไตรมาส", "โอนเปลี่ยนแปลงงบประมาณ"),
  internal: some("เบิกพัสดุ", "แจ้งซ่อมคอมพิวเตอร์", "จองห้องประชุม", "ใบลา", "ขอใช้รถ", "อบรมบุคลากร"),
};
const NEWS = ["ประกาศล่าสุดของหน่วยงาน", "แจ้งวันหยุดทำการ", "ปรับปรุงแบบฟอร์มใหม่", "ผลการพิจารณารอบที่ผ่านมา"].map((title, i) => ({ id: "n" + i, title, at: `2026-01-0${i + 1}T03:00:00Z` }));
export const exampleAround = (services: Service[], outside = true): Around => ({ outside, track: "", services, news: NEWS, contact: { address: "ที่อยู่ของหน่วยงาน", phone: "เบอร์โทรศัพท์", email: "อีเมล", hours: "วันและเวลาทำการ" } });

/** Grey lines where a block shows the work of a person. */
export const Outline = ({ w }: { w: Widget }) => <div className="mn-o"><i style={{ width: "34%" }} />{Array.from({ length: w.widget === "kpi" ? 3 : 5 }, (_, i) => <u key={i} />)}</div>;

/** width: of the page that is drawn; tall: how much of it is seen, against its width. */
export function Mini({ rows, services, look, width = 1200, tall = 0.75, wide = true }: { rows: PageRow[]; services?: Service[]; look?: Theme; width?: number; tall?: number; wide?: boolean }) {
  const around = useMemo(() => exampleAround(services ?? EXAMPLE.agency, wide), [services, wide]);
  // figures of an example are numbers, so that one sees what the block is
  const shown = useMemo(() => rows.map((r) => ({ ...r, cols: r.cols.map((c) => (c.widget === "figures" ? { ...c, values: [1284, 1107, 6] } : c.widget === "files" ? { ...c, items: c.items?.map((x) => ({ ...x, file: { id: "", name: "a.pdf", size: 0 } })) } : c)) })), [rows]);
  const dark = typeof document !== "undefined" && document.documentElement.dataset.theme === "dark";
  const vars = look ? themeVars(over(BASE, look), dark) : undefined;
  return <div className="mn" style={{ "--mn-w": width, aspectRatio: `1 / ${tall}`, ...vars } as React.CSSProperties} aria-hidden inert>
    <div className="mn-in"><AroundIs value={around}><div className={"pgs" + (wide ? " wide" : "")}>{shown.map((r, i) => <SectionRow key={i} row={r} draw={(w) => <Outline w={w} />} />)}</div></AroundIs></div></div>;
}

/**
 * The templates to choose from, each as a small picture of the whole page.
 * look: show them in their own colours, where choosing one also brings its
 * theme; without, in the colours there are now.
 */
export function TemplateGallery({ use, app, services, look, value, busy, onPick }: { use: PageUse; app: PageApp; services?: { process: string; title: string }[]; look?: boolean; value?: string; busy?: boolean; onPick: (x: SiteTemplate) => void }) {
  const known = useMemo(() => services?.length ? services.map((s): Service => ({ key: s.process, title: s.title, href: "#" })) : undefined, [services]);
  return <ul className="tpg">{siteTemplates.map((x) => <li key={x.key} className={"mn-p" + (value === x.key ? " on" : "")}><One x={x} use={use} app={app} services={known} look={look} />
    <button type="button" disabled={busy} aria-pressed={value === undefined ? undefined : value === x.key} onClick={(e) => { e.stopPropagation(); onPick(x); }}><b>{t(x.name)}</b><span>{t(x.about)}</span></button></li>)}</ul>;
}
function One({ x, use, app, services, look }: { x: SiteTemplate; use: PageUse; app: PageApp; services?: Service[]; look?: boolean }) {
  const own = services ?? EXAMPLE[x.key];
  const rows = useMemo(() => makePages(x.key, app, { for: use, services: own.map((s) => ({ process: s.key, title: s.title })) }).home.layout.rows, [x.key, use, app, own]);
  return <Mini rows={rows} services={own} look={look ? x.theme : undefined} tall={0.92} wide={use === "site"} width={use === "site" ? 1200 : 1040} />;
}
