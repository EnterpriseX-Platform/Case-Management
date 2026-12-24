"use client";
// The blocks records, record and action of a page: data of systems outside.
// Search, order and page of a list stand in the address, and so does the
// record of the page (?row=…). In the designer they only show their shape.
import { useCallback, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { Widget } from "@/lib/api";
import { viewingAs } from "@/lib/access";
import { same } from "@/lib/href";
import { t } from "@/lib/i18n";
import { findOp, type LinkedBlock, type LinkedColumn } from "@/lib/linked";
import { pageOpen, useAppOf } from "@/lib/linkedapps";
import { usePathname, useRouter, useSearchParams } from "@/lib/nav";
import { draftOf, siteNow } from "@/lib/tenant";
import { useLoad } from "@lowcode/core/useLoad";
import { tx } from "@lowcode/core/text";
import { aboutHere, opOf } from "@lowcode/data/about";
import { Grey, PreviewBand, Quiet, ReadTrouble } from "@lowcode/data/BlockState";
import RecordAction from "@lowcode/data/RecordAction";
import RecordForm from "@lowcode/data/RecordForm";
import { statusOf } from "@lowcode/data/reading";
import RecordTable, { type RowAct } from "@lowcode/data/RecordTable";
import type { AboutAnswer, Op } from "@lowcode/data/types";
import { heldBack, joined, readView, writeView, type View } from "@lowcode/data/view";
import { pick } from "../PortalWidgets";

const Title = ({ w }: { w: Widget }) => (w.widget !== "action" && pick(w, "title") ? <h3>{pick(w, "title")}</h3> : null);
const pageHref = (page: string, row?: string) => `/p/${encodeURIComponent(page)}${row ? `?row=${encodeURIComponent(row)}` : ""}`;

/** Whoever has no part in the app has no table either. */
const NOTHING: AboutAnswer = { release: 0, preview: false, tables: [], open: [] };

export function LinkedBlockView({ w }: { w: Widget }) {
  const path = usePathname();
  if (path.startsWith("/designer")) return <Sample w={w} page={pageOpen(path)} />;
  if (siteNow()) return null; // the public sees nothing of other systems
  if (viewingAs() && !draftOf()) return <div data-linked><Title w={w} /><Quiet>{t("Not shown while you look as another role")}</Quiet></div>;
  return <Live w={w} />;
}

function Live({ w }: { w: Widget }) {
  const d: LinkedBlock = w.data ?? {}, as = draftOf()?.as ?? "", box = useRef<HTMLDivElement>(null), r = useRouter(), search = useSearchParams().toString();
  const { data: about, error, reload } = useLoad(() => aboutHere(as).catch((x) => { if (statusOf(x) === 403) return NOTHING; throw x; }), [as]);
  const [place, setPlace] = useState(""), [held, setHeld] = useState<View>({}), [closed, setClosed] = useState(false);
  // the first block of the page is b1; the address says which list it speaks of
  useLayoutEffect(() => { setPlace(`b${[...document.querySelectorAll("[data-linked]")].indexOf(box.current!) + 1}`); }, []);
  const shut = useCallback(() => setClosed(true), []);
  const put = (q: string) => window.history.replaceState(null, "", window.location.pathname + (q ? `?${q}` : ""));
  const row = new URLSearchParams(search).get("row") ?? undefined;
  const setRow = (ref?: string) => { const p = new URLSearchParams(window.location.search); if (ref) p.set("row", ref); else p.delete("row"); put(p.toString()); };
  const op = (name?: string) => opOf(about, name)?.op, main = opOf(about, d.op) ?? (w.widget === "record" ? opOf(about, d.add) : undefined);
  const back = () => { if (d.after?.page) r.push(pageHref(d.after.page)); else r.back(); };
  const after = () => { if (d.after?.go === "back") { r.back(); return true; } if (d.after?.go === "page" && d.after.page) { r.push(pageHref(d.after.page)); return true; } return false; };

  let inner: React.ReactNode, none = closed;
  if (!about) inner = error ? <ReadTrouble bad={{ outcome: "error", words: error }} system="" again={reload} /> : w.widget === "action" ? null : <Grey rows={4} />;
  else if (!main) none = true;
  else if (w.widget === "records") inner = place && <List w={w} d={d} about={about} as={as} search={search} place={place} held={held} hold={setHeld} put={put} onClosed={shut} />;
  else if (w.widget === "record") inner = <RecordForm table={main.table} columns={d.columns} open={op(d.op)} add={op(d.add)} save={op(d.save)} remove={op(d.remove)} label={tx(d.label)} at={row} as={as} preview={about.preview} waiting={about.open ?? []} onRow={setRow} after={after} back={back} onClosed={shut} />;
  else if (row) inner = <RecordAction table={main.table} op={main.op} at={row} label={tx(d.label) || tx(main.op.name)} ask={d.ask} tone={w.tone} as={as} waiting={about.open ?? []} after={after} />;
  return <div ref={box} data-linked className={none || (about && w.widget === "action" && !row) ? "ox-none" : undefined}>
    {!none && <Title w={w} />}{!none && about?.preview && <PreviewBand />}
    {none ? <Quiet>{t("This is not open to you")}</Quiet> : about && w.widget === "action" && !row ? <Quiet>{t("Choose a record from the list first")}</Quiet> : inner}
  </div>;
}

function List({ w, d, about, as, search, place, held, hold, put, onClosed }: { w: Widget; d: LinkedBlock; about: AboutAnswer; as: string; search: string; place: string; held: View; hold: (v: View) => void; put: (q: string) => void; onClosed: () => void }) {
  const at = opOf(about, d.op), filters = d.filters, path = usePathname();
  // only what the block offers can be asked by the address
  const asked = useMemo<Op | undefined>(() => at && { ...at.op, filter: (at.op.filter ?? []).filter((k) => filters?.includes(k)) }, [at, filters]);
  const view = useMemo(() => (asked ? joined(readView(search, place, asked), held) : {}), [asked, search, place, held]);
  if (!at) return <Quiet>{t("This is not open to you")}</Quiet>;
  const { table, op } = at, add = opOf(about, d.add)?.op, addTo = d.addPage ?? d.open?.page, open = d.open?.page;
  const acts = (d.acts ?? []).flatMap((x): RowAct[] => { const o = opOf(about, x.op)?.op; return o ? [{ op: o, label: tx(x.label) || tx(o.name), tone: x.tone, ask: x.ask }] : []; });
  // the record beside its list on one page: the list stays as it is
  const rowHref = (page: string, ref: string) => { if (!same("screen", path.split("/")[2], page)) return pageHref(page, ref); const p = new URLSearchParams(search); p.set("row", ref); return `${pageHref(page)}?${p}`; };
  return <RecordTable table={table} op={op} columns={d.columns} size={d.size} filters={filters} view={view} onView={(v) => { hold(heldBack(v, table)); put(writeView(window.location.search, place, v, table)); }}
    hrefOf={open && table.ops.some((o) => o.does === "open") ? (ref) => rowHref(open, ref) : undefined} acts={acts} add={add && addTo ? { op: add, label: tx(d.label) || tx(add.name), href: pageHref(addTo) } : undefined}
    empty={tx(w.empty)} name={pick(w, "title") || tx(table.name)} as={as} preview={about.preview} open={about.open ?? []} onClosed={onClosed} />;
}

/** The shape of a block for who makes the page: nothing is asked, for a form here would really write. */
function Sample({ w, page }: { w: Widget; page: string }) {
  const { linked } = useAppOf(page), d: LinkedBlock = w.data ?? {}, at = findOp(linked, d.op) ?? findOp(linked, d.add);
  const named = (k: string): LinkedColumn | undefined => at?.table.columns.find((c) => c.key === k), keys = d.columns?.length ? d.columns : at?.op.columns ?? at?.op.inputs?.map((i) => i.column) ?? ["", "", ""];
  const word = (name?: string, label?: LinkedBlock["label"]) => tx(label) || tx(findOp(linked, name)?.op.name) || t("Button");
  if (w.widget === "action") return <div data-linked className="ox-acts"><button type="button" className={w.tone === "red" ? "btn-o danger" : "btn"} disabled>{word(d.op, d.label)}</button></div>;
  if (w.widget === "record") return <div data-linked><Title w={w} /><div className="ox-sample">{keys.map((k, i) => <div key={i}><span className="fld-l">{tx(named(k)?.label) || k}</span><i className="ox-g ox-box" /></div>)}</div>
    {(d.add || d.save || d.remove) && <div className="ox-acts">{(d.save || d.add) && <button type="button" className="btn" disabled>{word(d.save ?? d.add, d.label)}</button>}{d.remove && <button type="button" className="btn-o danger" disabled>{word(d.remove)}</button>}</div>}</div>;
  return <div data-linked><Title w={w} />{d.add && <div className="cx-tools"><span className="ox-add"><button type="button" className="btn" disabled>{word(d.add, d.label)}</button></span></div>}
    <div className="cx-wrap wq-scroll"><table className="tbl cx"><thead><tr>{keys.map((k, i) => <th key={i}>{tx(named(k)?.label) || k}</th>)}{!!d.acts?.length && <th />}</tr></thead>
      <tbody>{[0, 1, 2].map((n) => <tr key={n}>{keys.map((k, i) => <td key={i} data-l={tx(named(k)?.label)}><i className="ox-g" /></td>)}{!!d.acts?.length && <td className="cl-acts">{d.acts.map((x, i) => <button key={i} type="button" className="btn-s cl-act" disabled>{word(x.op, x.label)}</button>)}</td>}</tr>)}</tbody></table></div></div>;
}
