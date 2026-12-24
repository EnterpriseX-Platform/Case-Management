"use client";
// The side of the page editor: only what cannot be done on the page itself.
// Words are written where they stand.
import Dropdown from "@lowcode/ui/Dropdown";
import { FileField } from "@lowcode/forms/Files";
import type { PageRow, Section, Widget } from "@/lib/api";
import { t } from "@/lib/i18n";
import { GROUNDS } from "@/components/blocks/Motif";
import { drawnAs, isDrawn } from "@/components/blocks/Sections";
import { iconFor } from "@/components/blocks/icons";
import type { Service } from "@/components/blocks/around";
import { say, type Item, type Lang } from "@/components/blocks/Words";
import BlockProps from "./BlockProps";
import { ShowTo, StepsLook } from "./MoreProps";
import { inList } from "./edit";
import { ButtonsEdit, Moves, PictureOrDrawing, Prop, Seg, ServiceIconPick } from "./PagePicks";

type P = { w: Widget; set: (p: Partial<Widget>) => void; lang: Lang; services: Service[]; section: PageRow; /** the section, and the block with it as one change */ setSection: (p: Partial<Section>, block?: Partial<Widget>) => void };

export default function BlockSide(p: P) {
  const { w, set } = p;
  // blocks from before there were sections, and those that show work, keep their own settings
  if (!isDrawn(w)) return <BlockProps w={w} set={set} />;
  return <><Own {...p} /><ShowTo w={w} set={set} /></>;
}

const LOOKS = [["split", "Beside a drawing"], ["search", "Search in the middle"], ["picture", "Over a picture"]] as const;
const FIGURES = [["received", "Requests received"], ["finished", "Requests finished"], ["days", "Usual time needed"]] as const;

function Own({ w, set, lang, services, section, setSection }: P) {
  const items = w.items ?? [], put = (i: number, p: Partial<Item>) => set({ items: inList.set(items, i, p) });
  const buttons = <ButtonsEdit list={w.buttons} lang={lang} set={(x) => set({ buttons: x })} />;
  const rows = (add: string, more?: (x: Item, i: number) => React.ReactNode, fresh: Item = {}) => <div className="bp-items">{items.map((x, i) => { const name = say(x, "title", lang) || x.file?.name || `${i + 1}`; return <div key={i} className="bp-item">
    <div className="pd-it"><b>{name}</b><Moves i={i} n={items.length} name={name} move={(by) => set({ items: inList.move(items, i, by) })} drop={() => set({ items: inList.drop(items, i) })} /></div>{more?.(x, i)}</div>; })}
    <button type="button" className="btn-s" onClick={() => set({ items: [...items, fresh] })}>{t(add)}</button></div>;
  const line = (label: string, v: string | undefined, on: (v?: string) => void, ph?: string, type = "text") => <input type={type} aria-label={t(label)} placeholder={ph ?? t(label)} value={v ?? ""} onChange={(x) => on(x.target.value || undefined)} />;

  switch (drawnAs(w)) {
    case "hero": {
      const look = w.look ?? "split";
      return <><Seg label="How it is laid out" of={LOOKS} value={look as "split"} onChange={(k) => { const b = { look: k, ...(k === "search" ? { search: undefined } : {}) };
        if (k === "picture") setSection({ ground: "picture", motif: section.ground === "picture" ? section.motif : w.motif, image: section.image ?? w.image }, b); else if (section.ground === "picture") setSection({ ground: "tint", motif: undefined, image: undefined }, b); else set(b); }} />
        {look === "split" && <PictureOrDrawing w={w} set={set} none="city" />}
        {look === "search" && <PictureOrDrawingOnly w={w} set={set} />}
        {look === "picture" && <PictureOrDrawing w={{ image: section.image, motif: section.motif }} set={(x) => setSection({ ground: "picture", image: x.image, motif: x.motif })} none="city" />}
        {look !== "search" && <Seg label="Search over the services" of={[["", "Without"], ["on", "With"]] as const} value={w.search ? "on" : ""} onChange={(k) => set({ search: k ? true : undefined })} />}{buttons}</>;
    }
    case "services": {
      // every service has a line here; what is changed is kept for that service only
      const known = new Map(services.map((s) => [s.key, s])), told = items.filter((x) => x.ref && known.has(x.ref)), all: Item[] = [...told, ...services.filter((s) => !told.some((x) => x.ref === s.key)).map((s) => ({ ref: s.key }))];
      return <><Seg label="How it is laid out" of={[["tiles", "With drawings"], ["list", "As a list"]] as const} value={w.look === "list" ? "list" : "tiles"} onChange={(look) => set({ look })} />
        <Seg label="How many" of={[[0, "All"], [4, "4"], [6, "6"], [8, "8"]] as const} value={(w.count ?? 0) as 0} onChange={(n) => set({ count: n || undefined })} />
        <Prop label="Order, icons and which are shown"><div className="bp-items">{all.map((x, i) => { const s = known.get(x.ref!)!; return <div key={x.ref} className={"pd-sv" + (x.hide ? " off" : "")}>
          <ServiceIconPick label={s.title} value={x.icon} usual={iconFor(s.title)} onChange={(icon) => set({ items: inList.set(all, i, { icon }) })} /><span>{s.title}</span>
          <button type="button" className="link small" aria-pressed={!x.hide} onClick={() => set({ items: inList.set(all, i, { hide: x.hide ? undefined : true }) })}>{t(x.hide ? "Show" : "Hide")}</button><Moves i={i} n={all.length} name={s.title} move={(by) => set({ items: inList.move(all, i, by) })} /></div>; })}</div></Prop>
        <p className="small muted">{t("New services come at the end by themselves. Their names and descriptions are those of the app.")}</p></>;
    }
    case "figures": return <><Prop label="Figures">{rows("Add a figure", (x, i) => <><Dropdown placeholder={t("Choose a service")} value={x.ref ?? ""} options={services.map((s) => ({ value: s.key, label: s.title }))} onChange={(v) => put(i, { ref: v || undefined })} />
      <Dropdown value={x.count ?? "received"} options={FIGURES.map(([value, l]) => ({ value, label: t(l) }))} onChange={(v) => put(i, { count: v as Item["count"] })} /></>, { count: "received", ref: services[0]?.key })}</Prop>
      <p className="small muted">{t("They are counted by the system for everybody to see. A usual time is shown once there are enough finished requests.")}</p></>;
    case "steps": return <><StepsLook w={w} set={set} /><Prop label="Steps">{rows("Add a step", (x, i) => line("Address (may stay empty)", x.url, (url) => put(i, { url })))}</Prop>{buttons}</>;
    case "faq": return <Prop label="Questions">{rows("Add a question")}</Prop>;
    case "beside": return <><Seg label="The picture stands" of={[["left", "At the left"], ["right", "At the right"]] as const} value={w.look === "left" ? "left" : "right"} onChange={(look) => set({ look })} /><PictureOrDrawing w={w} set={set} none="people" />{buttons}</>;
    case "image": return <PictureOrDrawing w={w} set={set} />;
    case "contact": return <Prop label="People and offices">{rows("Add a person or office", (x, i) => <>{line("Telephone", x.phone, (phone) => put(i, { phone }), undefined, "tel")}{line("E-mail", x.email, (email) => put(i, { email }), undefined, "email")}{line("Address of a map or page", x.url, (url) => put(i, { url }), "https://")}
      <FileField multiple={false} value={x.image ? [x.image] : []} onChange={(v) => put(i, { image: v[0] })} /></>)}{!items.length && <p className="small muted">{t("Without any entry the contact of the site is shown.")}</p>}</Prop>;
    case "logos": return <Prop label="Logos">{rows("Add a logo", (x, i) => <><FileField multiple={false} value={x.image ? [x.image] : []} onChange={(v) => put(i, { image: v[0] })} />{line("Address", x.url, (url) => put(i, { url }), "https://")}</>)}</Prop>;
    case "files": return <Prop label="Files">{rows("Add a file", (x, i) => <FileField multiple={false} value={x.file ? [x.file] : []} onChange={(v) => put(i, { file: v[0] })} />)}</Prop>;
    case "links": return <Prop label="Links">{rows("Add a link", (x, i) => <><ServiceIconPick label={say(x, "title", lang)} value={x.icon} onChange={(icon) => put(i, { icon })} />{line("Address", x.url, (url) => put(i, { url }), "https://")}</>)}</Prop>;
    case "news": return <Seg label="How many" of={[[3, "3"], [4, "4"], [6, "6"]] as const} value={(w.count ?? 4) as 4} onChange={(count) => set({ count })} />;
    case "call": return buttons;
    default: return <p className="small muted">{t("Write on the page itself. There is nothing more to choose for this block.")}</p>;
  }
}
const PictureOrDrawingOnly = ({ w, set }: Pick<P, "w" | "set">) => <PictureOrDrawing w={{ motif: w.motif }} set={(x) => set({ motif: x.motif })} none="city" noPicture />;

/** What lies behind a section. */
export function SectionSide({ row, set }: { row: PageRow; set: (p: Partial<Section>) => void }) {
  if (row.ground === "picture") return <PictureOrDrawing w={{ image: row.image, motif: row.motif }} set={(x) => set({ image: x.image, motif: x.motif })} none="city" />;
  return <Seg label="Pattern behind it" of={[["", "None"], ...GROUNDS.map((g) => [g.value, g.label] as const)] as (readonly [string, string])[]} value={GROUNDS.some((g) => g.value === row.motif) ? row.motif! : ""} onChange={(k) => set({ motif: k || undefined })} />;
}
