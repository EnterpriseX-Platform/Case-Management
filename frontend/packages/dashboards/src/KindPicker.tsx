"use client";
// How a chart is drawn, chosen from small pictures; the one that suits what is
// counted is marked, and a kind that lacks something says what.
import { t } from "@lowcode/core/i18n";
import { Kind, kindOf, KINDS, lacks, suggest, withKind } from "./kinds";
import type { Widget } from "./model";

const A = "var(--series-1)", B = "var(--series-2)", C = "var(--series-3)";
const box = (x: number, y: number, w: number, h: number, fill: string, o = 1) => <rect key={`${x}.${y}`} x={x} y={y} width={w} height={h} fill={fill} opacity={o} />;
const line = (points: string, stroke: string) => <polyline points={points} fill="none" stroke={stroke} strokeWidth={2.5} strokeLinejoin="round" />;
const ring = (from: number, to: number, stroke: string) => { const p = (a: number) => `${24 + 11 * Math.cos(a)},${16 + 11 * Math.sin(a)}`; return <path d={`M${p(from)}A11,11 0 ${to - from > Math.PI ? 1 : 0} 1 ${p(to)}`} fill="none" stroke={stroke} strokeWidth={6} />; };
const PICTURE: Record<Kind, React.ReactNode> = {
  bars: <>{box(6, 14, 8, 16, A)}{box(20, 5, 8, 25, A)}{box(34, 19, 8, 11, A)}</>,
  stacked: <>{box(6, 18, 8, 12, A)}{box(6, 11, 8, 6, B)}{box(20, 14, 8, 16, A)}{box(20, 4, 8, 9, B)}{box(34, 22, 8, 8, A)}{box(34, 14, 8, 7, B)}</>,
  full: <>{box(6, 16, 8, 14, A)}{box(6, 3, 8, 12, B)}{box(20, 11, 8, 19, A)}{box(20, 3, 8, 7, B)}{box(34, 21, 8, 9, A)}{box(34, 3, 8, 17, B)}</>,
  lines: <>{line("4,24 16,12 28,18 44,5", A)}{line("4,28 16,24 28,25 44,16", B)}</>,
  area: <><polygon points="4,30 4,22 16,10 28,17 44,5 44,30" fill={A} opacity={0.35} />{line("4,22 16,10 28,17 44,5", A)}</>,
  combo: <>{box(6, 16, 8, 14, A)}{box(20, 11, 8, 19, A)}{box(34, 18, 8, 12, A)}{line("6,12 24,5 42,9", B)}</>,
  donut: <>{ring(-1.57, 1.2, A)}{ring(1.3, 3.2, B)}{ring(3.3, 4.6, C)}</>,
  gauge: <><path d="M8,27A16,16 0 0 1 40,27" fill="none" stroke="var(--cds-border-subtle)" strokeWidth={6} /><path d="M8,27A16,16 0 0 1 31,12.8" fill="none" stroke={A} strokeWidth={6} /></>,
  heat: <>{[0, 1, 2].flatMap((y) => [0, 1, 2, 3].map((x) => box(5 + x * 10, 3 + y * 9, 9, 8, B, [0.9, 0.3, 0.5, 0.15, 0.4, 0.8, 0.2, 0.6, 0.15, 0.5, 0.9, 0.35][y * 4 + x])))}</>,
  treemap: <>{box(4, 3, 22, 27, A)}{box(27, 3, 17, 15, B)}{box(27, 19, 9, 11, C)}{box(37, 19, 7, 11, C, 0.5)}</>,
  radar: <><polygon points="24,2 39,12 33,29 15,29 9,12" fill="none" stroke="var(--cds-border-strong)" /><polygon points="24,7 34,13 29,24 17,26 14,13" fill={A} fillOpacity={0.3} stroke={A} strokeWidth={2} /></>,
  flow: <><path d="M8,3C24,3 24,12 40,12L40,22C24,22 24,13 8,13Z" fill={A} opacity={0.5} /><path d="M8,17C24,17 24,3 40,3L40,10C24,10 24,29 8,29Z" fill={B} opacity={0.5} />{box(4, 3, 4, 11, A)}{box(4, 17, 4, 12, B)}{box(40, 3, 4, 27, C)}</>,
  table: <>{[3, 12, 21].map((y) => <g key={y}>{box(4, y, 18, 6, "var(--cds-border-strong)", y === 3 ? 1 : 0.4)}{box(26, y, 18, 6, "var(--cds-border-strong)", y === 3 ? 1 : 0.4)}</g>)}</>,
};

export default function KindPicker({ w, choices, onChange }: { w: Widget; /** how many values the group can have */ choices?: number; onChange: (p: Partial<Widget>) => void }) {
  const now = kindOf(w), best = suggest(w, choices), need = lacks(w);
  return <div className="fb-prop"><span>{t("Show as")}</span>
    <div className="db-kinds" role="radiogroup" aria-label={t("Show as")}>{KINDS.map((k) => (
      <button type="button" key={k.value} role="radio" aria-checked={now === k.value} className={now === k.value ? "on" : lacks(w, k.value) ? "off" : ""} title={lacks(w, k.value) && t(lacks(w, k.value)!)} onClick={() => onChange(withKind(w, k.value))}>
        <svg viewBox="0 0 48 32" aria-hidden>{PICTURE[k.value]}</svg><span>{t(k.label)}</span>{k.value === best && <small>{t("Suits this")}</small>}</button>))}</div>
    {need && <p className="small db-need">{t(need)}</p>}
  </div>;
}
