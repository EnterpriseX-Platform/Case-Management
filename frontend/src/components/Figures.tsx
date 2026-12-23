"use client";
// Figures in one row: the number large, what it counts under it. One that
// leads somewhere is a link; a bad one is told by its colour and its words.
import Link from "@/components/TLink";

export type Figure = { label: string; value: string | number; href?: string; tone?: "bad" | "warn"; note?: string };
export default function Figures({ list, label }: { list: Figure[]; label: string }) {
  return <ul className="fgr" aria-label={label}>{list.map((x) => {
    const inner = <><b>{x.value}</b><span>{x.label}</span>{x.note && <small>{x.note}</small>}</>;
    return <li key={x.label} className={x.tone ? `fgr-${x.tone}` : ""}>{x.href ? <Link href={x.href}>{inner}</Link> : <div>{inner}</div>}</li>;
  })}</ul>;
}
