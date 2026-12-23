"use client";
// The look of the organisation or of one app: colours, logo, font, size,
// corners, density and light/dark, beside a live preview. An app only sets
// what differs from the organisation (base).
import { BASE, over } from "@lowcode/look/design";
import { t } from "@/lib/i18n";
import { useEffect, useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import DropZone from "@lowcode/ui/DropZone";
import { contrast, FONTS, isHex, onColor, PRESETS, Theme, themeVars } from "@lowcode/look/theme";

export function ThemeForm({ d, base, name, onChange, onError, children }: { d: Theme; base?: Theme; name?: string; onChange: (d: Theme) => void; onError: (e?: string) => void; children?: React.ReactNode }) {
  const set = (p: Partial<Theme>) => onChange(Object.fromEntries(Object.entries({ ...d, ...p }).filter(([, v]) => v !== undefined)) as Theme);
  const usual = over(BASE, base), all = over(usual, d);
  const accent = isHex(all.accent) ? all.accent! : "#0f62fe", header = isHex(all.header) ? all.header! : "#161616";
  const pvDark = all.mode === "dark";
  const logo = (fs: File[]) => {
    const f = fs[0];
    if (!f) return;
    if (f.size > 300_000) { onError(t("The logo is too large (keep it under 300 KB)")); return; }
    const r = new FileReader();
    r.onload = () => { onError(undefined); set({ logo: String(r.result) }); };
    r.readAsDataURL(f);
  };
  return (
      <div className="th">
        <section className="th-form">
          <h3>{t("Ready-made themes")}</h3>
          <div className="th-presets">
            {PRESETS.map((p) => (
              <button key={p.name} className={d.accent === p.theme.accent && d.header === p.theme.header ? "on" : ""} onClick={() => set(p.theme)}>
                <i style={{ background: p.theme.accent }} /><i style={{ background: p.theme.header }} />{t(p.name)}
              </button>
            ))}
          </div>

          {base ? <h3>{t("Logo")}</h3> : <h3>{t("Name and logo")}</h3>}
          {!base && <>
          <label className="fb-prop"><span>{t("System name")}</span><input value={d.product ?? ""} placeholder="Case Management" onChange={(x) => set({ product: x.target.value || undefined })} /></label>
          <label className="fb-prop"><span>{t("Organisation")}</span><input value={d.org ?? ""} onChange={(x) => set({ org: x.target.value || undefined })} /></label>
          </>}
          <div className="fb-prop">{!base && <span>{t("Logo")}</span>}
            {d.logo ? <div className="th-logo"><img src={d.logo} alt="" /><button className="btn-s danger" onClick={() => set({ logo: undefined })}>{t("Remove")}</button></div>
              : <DropZone accept="image/png,image/jpeg,image/svg+xml,image/webp" onFiles={logo} label={t("Drop a PNG, SVG or JPEG logo")} />}
          </div>

          <h3>{t("Colours")}</h3>
          <ColorField label={t("Main colour (buttons, links, selection)")} value={d.accent} fallback={base?.accent || "#0f62fe"} onChange={(v) => set({ accent: v })} />
          <Reads on={accent} />
          <ColorField label={t("Header bar")} value={d.header} fallback={base?.header || "#161616"} onChange={(v) => set({ header: v })} />
          <Reads on={header} />

          <h3>{t("Type")}</h3>
          <label className="fb-prop"><span>{t("Font")}</span><Dropdown options={FONTS.map((f) => ({ value: f, label: f }))} value={d.font ?? usual.font} onChange={(v) => set({ font: v === (usual.font) ? undefined : v })} /></label>
          <div className="fb-prop"><span>{t("Base text size")}</span>
            <div className="fb-seg th-seg">{[13, 14, 15, 16].map((n) => <button key={n} className={(d.baseSize ?? base?.baseSize ?? 14) === n ? "on" : ""} onClick={() => set({ baseSize: n === (base?.baseSize ?? 14) ? undefined : n })}>{n}</button>)}</div></div>

          <h3>{t("Shape and density")}</h3>
          <div className="fb-prop"><span>{t("Corners")}</span>
            <div className="fb-seg th-seg">{[{ v: 0, l: t("Square") }, { v: 2, l: "2" }, { v: 4, l: "4" }, { v: 8, l: "8" }].map((o) => <button key={o.v} className={(d.radius ?? usual.radius) === o.v ? "on" : ""} onClick={() => set({ radius: o.v === (usual.radius) ? undefined : o.v })}>{o.l}</button>)}</div></div>
          <div className="fb-prop"><span>{t("Density")}</span>
            <div className="fb-seg th-seg">{[{ v: "compact", l: t("Compact") }, { v: "normal", l: t("Normal") }, { v: "comfortable", l: t("Comfortable") }].map((o) => <button key={o.v} className={(d.density ?? base?.density ?? "normal") === o.v ? "on" : ""} onClick={() => set({ density: o.v === (base?.density ?? "normal") ? undefined : o.v })}>{o.l}</button>)}</div></div>
          <div className="fb-prop"><span>{t("Appearance")}</span>
            <div className="fb-seg th-seg">{[{ v: "light", l: t("Light") }, { v: "dark", l: t("Dark") }, { v: "system", l: t("Follow device") }].map((o) => <button key={o.v} className={(d.mode ?? base?.mode ?? "light") === o.v ? "on" : ""} onClick={() => set({ mode: o.v === (base?.mode ?? "light") ? undefined : o.v })}>{o.l}</button>)}</div></div>
          <label className="fb-prop"><span>{t("Footer text")}</span><input value={d.footer ?? ""} onChange={(x) => set({ footer: x.target.value || undefined })} /></label>
        </section>

        <section className="th-side">
          <h3>{t("Preview")}</h3>
          <div className="th-pv" data-theme={pvDark ? "dark" : "light"} style={{ ...(themeVars(all, pvDark) as React.CSSProperties), fontFamily: "var(--font)", fontSize: all.baseSize ? `${all.baseSize}px` : undefined }}>
            <div className="th-pv-hdr">{all.logo && <img src={all.logo} alt="" />}<b>{name || all.product || "Case Management"}</b><span className="th-sp" /><span>{t("Notifications")}</span><span>{t("Somsri K.")}</span></div>
            <div className="th-pv-body">
              <div className="th-pv-side"><div className="on">{t("My work")}</div><div>{t("Cases")}</div><div>{t("New case")}</div></div>
              <div className="th-pv-main">
                <div className="th-pv-title">{t("Inspect delivery")}</div>
                <div className="th-pv-lbl">{t("Inspection result")}</div>
                <div className="th-pv-choice"><span className="on">{t("Complete")}</span><span>{t("Incomplete")}</span></div>
                <div className="th-pv-lbl">{t("Inspection date")}</div>
                <div className="th-pv-in">26/11/2026</div>
                <table className="th-pv-tbl"><tbody>
                  <tr><td>PR-2026-00128</td><td>{t("Office chairs")}</td><td className="r">142,000</td></tr>
                  <tr><td>PR-2026-00131</td><td>{t("Laser printers")}</td><td className="r">186,600</td></tr>
                </tbody></table>
                <div className="th-pv-btns"><span className="th-pv-btn">{t("Save and continue")}</span><span className="th-pv-link">{t("Case history")}</span></div>
              </div>
            </div>
            {all.footer && <div className="th-pv-foot">{all.footer}</div>}
          </div>
          {children}
        </section>
      </div>
  );
}

/** Which text goes on a colour; there is always one that can be read. */
function Reads({ on }: { on: string }) {
  const fg = onColor(on);
  return <div className="th-check ok">{t(fg === "#ffffff" ? "White text" : "Black text")} {contrast(on, fg).toFixed(1)} : 1, {t("meets WCAG AA")}</div>;
}

export function ColorField({ label, value, fallback, onChange }: { label: string; value?: string; fallback: string; onChange: (v?: string) => void }) {
  const [txt, setTxt] = useState(value ?? "");
  useEffect(() => setTxt(value ?? ""), [value]);
  return (
    <div className="fb-prop"><span>{label}</span>
      <div className="th-color">
        <input type="color" aria-label={label} value={isHex(value) ? value : fallback} onChange={(x) => onChange(x.target.value)} />
        <input className="mono" value={txt} placeholder={fallback} onChange={(x) => { setTxt(x.target.value); if (isHex(x.target.value)) onChange(x.target.value.toLowerCase()); if (!x.target.value) onChange(undefined); }} />
      </div>
    </div>
  );
}
