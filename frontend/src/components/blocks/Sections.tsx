"use client";
// A page made of sections: each has its ground, width and space, and blocks in
// up to twelve columns that go under each other when they do not fit.
import { useEffect, useState } from "react";
import type { PageRow, Section, Widget } from "@/lib/api";
import { useAround, usePicture } from "./around";
import { BigHeading, Beside, Call, CodeBox, Contacts, Figures, FileList, Hero, LinkList, Logos, NewsRow, nothing, PictureWide, Questions, Services, StepsRow, TextBlock } from "./Blocks";
import Motif, { MOTIFS, Pattern } from "./Motif";
import { SCRIM, scrimFor } from "./scrim";
import { Buttons } from "./parts";

const DRAWN: Record<string, React.ComponentType<{ w: Widget }>> = {
  hero: Hero, services: Services, figures: Figures, steps: StepsRow, news: NewsRow, faq: Questions, beside: Beside, contact: Contacts, logos: Logos, files: FileList, codebox: CodeBox, call: Call,
  heading: BigHeading, markdown: TextBlock, image: PictureWide, links: LinkList,
};
/** Blocks that are only drawn the new way, wherever they stand. */
export const NEW_BLOCKS = new Set(["hero", "services", "figures", "beside", "logos", "files", "codebox"]);
/** A notice with buttons of its own is a call to do something; the others stay the bar across the page. */
export const drawnAs = (w: Widget) => (w.widget === "banner" && w.look === "call" ? "call" : w.widget);
export const isSection = (r: PageRow) => !!(r.ground || r.width || r.space) || r.cols.some((c) => NEW_BLOCKS.has(c.widget));
/** Plain steps are a card with a list, in a section as on any page. */
export const isDrawn = (w: Widget) => drawnAs(w) in DRAWN && !(w.widget === "steps" && w.look === "plain");

export function Drawn({ w }: { w: Widget }) {
  const X = DRAWN[drawnAs(w)];
  return X ? <X w={w} /> : null;
}

/** What lies behind the words of a section "picture": the picture under a layer just dark enough, or a drawing at its side. */
function Behind({ s }: { s: Section }) {
  const url = usePicture(s.image), [a, setA] = useState(0.8);
  useEffect(() => {
    if (!url) return;
    let on = true;
    const im = new Image();
    im.onload = () => {
      const c = document.createElement("canvas"), x = c.getContext("2d", { willReadFrequently: true });
      if (!on || !x) return;
      c.width = 64; c.height = 40; x.drawImage(im, 0, 0, 64, 40);
      try { setA(scrimFor(x.getImageData(0, 0, 64, 40).data)); } catch { /* the dark layer stays */ }
    };
    im.src = url;
    return () => { on = false; };
  }, [url]);
  if (!s.image) return <div className="ps-m" aria-hidden><Motif name={s.motif && MOTIFS.some((m) => m.value === s.motif) ? s.motif : "city"} /></div>;
  return <div className="ps-i" aria-hidden style={{ "--a": a, "--scrim": SCRIM.join(" ") } as React.CSSProperties}>{url && <img src={url} alt="" />}</div>;
}

/** draw: how a block is drawn that is not one of these (work lists, dashboards …). */
export function SectionRow({ row, draw, wrap }: {
  row: PageRow; draw: (w: Widget) => React.ReactNode; /** the editor puts something around every block */ wrap?: (w: Widget, j: number, inner: React.ReactNode) => React.ReactNode;
}) {
  const around = useAround(), left = wrap ? row.cols : row.cols.filter((w) => !nothing(w, around));
  if (!left.length) return null;
  const cols = left.length === 1 && row.cols.length > 1 ? [{ ...left[0], width: 12 }] : left; // the one that stays takes the room
  const ground = row.ground ?? "plain", alone = cols.length === 1 && (cols[0].width || 12) === 12, deep = ground === "deep" || ground === "picture";
  return <section className={`ps ps-${ground} psw-${row.width ?? "page"} pss-${row.space ?? "normal"}${deep ? " ps-dark" : ""}${alone ? ` ps-only-${drawnAs(cols[0])}${cols[0].widget === "hero" ? ` ps-${cols[0].look ?? "split"}` : ""}` : ""}${ground === "picture" && !row.image ? " ps-drawn" : ""}`}>
    {ground === "picture" ? <Behind s={row} /> : <Pattern name={row.motif} />}
    <div className="ps-in">{cols.map((w, j) => {
      const inner = isDrawn(w) ? <Drawn w={w} /> : w.widget === "button" && w.buttons ? <Buttons w={w} /> : draw(w);
      const box = isDrawn(w) || ["banner", "button", "greeting"].includes(w.widget) ? `pb pb-${w.widget}` : `scol sw-${w.widget}`;
      return <div key={j} className={box} style={{ "--w": w.width || 12 } as React.CSSProperties}>{wrap ? wrap(w, j, inner) : inner}</div>;
    })}</div>
  </section>;
}
