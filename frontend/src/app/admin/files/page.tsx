"use client";
// Rules for files that people attach: how large, which kinds, and how they are kept.
import { useEffect, useState } from "react";
import { api, FileLimits } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { clean, kindsOf, others, switched, withOthers } from "@/lib/filetypes";
import Icon from "@lowcode/ui/Icon";
import { Err, Field, Page } from "@/components/ui";

type Settings = Record<string, unknown> & { files?: { maxMb?: number; types?: string[] } };
const WHERE: Record<string, string> = { dir: "Folder on the server", s3: "Separate file store" };

export default function FileSettingsPage() {
  const { data, error } = useLoad(() => Promise.all([api.get<Settings>("/api/settings"), api.get<FileLimits>("/api/files/limits")]));
  const [mb, setMb] = useState("");
  const [list, setList] = useState<string[]>([]);
  const [other, setOther] = useState("");
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  useEffect(() => {
    if (!data) return;
    setMb(String(data[0].files?.maxMb || data[1].maxBytes / (1 << 20)));
    const x = clean(data[0].files?.types?.length ? data[0].files.types : data[1].types);
    setList(x); setOther(others(x));
  }, [data]);
  const lim = data?.[1], size = Number(mb) || 0;
  const change = (f: () => void) => { f(); setMsg(undefined); };
  const save = async () => {
    try {
      await api.put("/api/settings", { files: { maxMb: size, types: list } });
      setMsg(t("Saved")); setE(undefined);
    } catch (x) { setE((x as Error).message); }
  };
  const safe = (good: boolean, yes: string, no: string, what: string) => <li className={good ? "fs-yes" : "fs-no"}><Icon name={good ? "check" : "shield"} size={20} /><div><b>{t(good ? yes : no)}</b><span>{t(what)}</span></div></li>;
  return (
    <Page title={t("Files")} actions={<>{msg && <span className="small th-ok" role="status">{msg}</span>}<button className="btn" disabled={!data || size < 1 || !list.length} onClick={save}>{t("Save")}</button></>}>
      <Err e={error ?? e} />
      <p className="ad-lead">{t("These rules hold for every file that is attached to a case, by staff and by the public. A question of a form may be stricter, never looser.")}</p>
      {data && <div className="fs-pg">
        <section className="card">
          <h3>{t("What may be attached")}</h3>
          <Field label={t("Largest file (MB)")} hint={size < 1 ? t("Write at least 1") : undefined}><input className="fs-mb" type="number" min={1} value={mb} onChange={(x) => change(() => setMb(x.target.value))} /></Field>
          <div className="fld"><span className="fld-l">{t("Accepted file types")}</span>
            <div className="fs-kinds">{kindsOf(list).map((g) => <label key={g.value} className="chk"><input type="checkbox" checked={g.on && !g.part} ref={(x) => { if (x) x.indeterminate = g.part; }} onChange={() => change(() => setList(switched(list, g.value, !g.on || g.part)))} />
              <span><b>{t(g.label)}</b><small>{(g.on ? g.has : g.types).join(", ")}</small></span></label>)}</div></div>
          <Field label={t("Other types")} hint={t("Endings of the file name, separated by commas")}><input value={other} placeholder="dwg, kmz" onChange={(x) => change(() => { setOther(x.target.value); setList(withOthers(list, x.target.value)); })} /></Field>
          {!list.length && <div className="warn" role="alert">{t("Choose at least one kind of file")}</div>}
        </section>
        <section className="card">
          <h3>{t("How files are kept")}</h3>
          <ul className="fs-safe">
            {safe(!!lim?.encrypted, "Files are encrypted", "Files are not encrypted yet", lim?.encrypted ? "Whoever gets hold of the store cannot read them." : "Ask whoever runs the server to set a key. Files kept before stay readable.")}
            {safe(!!lim?.scanned, "Every file is checked for viruses", "Files are not checked for viruses yet", lim?.scanned ? "A file with a virus is refused at once." : "Ask whoever runs the server to connect a virus checker.")}
            <li><Icon name="box" size={20} /><div><b>{t(WHERE[lim?.storage ?? ""] ?? "In the database")}</b><span>{t("Where the files are")}</span></div></li>
          </ul>
        </section>
      </div>}
    </Page>
  );
}
