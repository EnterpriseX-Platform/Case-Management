"use client";
// The figures of one panel written as a list: what it is at the left, how much
// at the right. For a card of a page that has no room for a chart.
import { Fragment } from "react";
import { t } from "@lowcode/core/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { formatOf } from "./ChartBody";
import type { DashFilter } from "./Drill";
import { limitCss, toneCss, write } from "./figures";
import type { Col, Widget } from "./model";
import { asked } from "./query";
import { colName, groupName } from "./words";

export default function PanelLines({ w, filter }: { w: Widget; filter: DashFilter }) {
  const { data: res, error } = useLoad(() => asked(w, filter), [JSON.stringify([w, filter])]);
  if (error) return <p className="muted small">{t("No figures here")}</p>;
  if (!res) return <div className="pg-ln-w" />;
  if (!res.rows.length) return <p className="muted small">{t("No data for this period")}</p>;
  return <dl className="pg-ln">{res.rows.map((r, i) => {
    // key figures have one in each row, a chart one in each column; what they are compared with has no room here
    const at = w.type === "figures" ? [i] : (res.cols ?? [{ measure: 0 } as Col]).flatMap((c, j) => (c.kind ? [] : [j]));
    return <div key={i}><dt>{w.type === "figures" ? r[0] : groupName(w.groupBy, String(r[0]))}</dt><dd>{at.map((j) => {
      const c = res.cols?.[j] ?? { measure: j }, v = r[w.type === "figures" ? 1 : j + 1];
      const x = v == null ? undefined : write(Number(v), formatOf(w, c), c.format === "percent"), color = limitCss(x?.color) ?? (w.type === "figures" ? toneCss(w.measures?.[c.measure]?.tone) : undefined);
      const n = <b style={color ? { color } : undefined}>{x?.text ?? "—"}{x?.unit && ` ${x.unit}`}</b>;
      return at.length > 1 ? <span key={j}><small>{colName(w, res, j)}</small> {n}</span> : <Fragment key={j}>{n}</Fragment>;
    })}</dd></div>;
  })}</dl>;
}
