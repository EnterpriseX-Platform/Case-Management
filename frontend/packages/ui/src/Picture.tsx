"use client";
// A picture kept as a file of the system: fetched with the reader's rights.
import { useEffect, useState } from "react";
import type { FileRef } from "@lowcode/core/types";
import { host } from "@lowcode/core/host";
import { useOutside } from "@lowcode/core/outside";

const seen = new Map<string, Promise<string>>();
export default function Picture({ file, alt, className }: { file?: FileRef; alt?: string; className?: string }) {
  const [url, setUrl] = useState<string>();
  const id = file?.id, outside = !!useOutside(); // a page for everyone
  useEffect(() => {
    if (!id) return setUrl(undefined);
    let on = true;
    const read = host().files?.read, k = `${outside ? "outside" : ""}/${host().space?.() ?? ""}/${id}`;
    if (!read) return;
    if (!seen.has(k)) { const p = read(id, { preview: true, outside }).then((b) => URL.createObjectURL(b)); p.catch(() => seen.delete(k)); seen.set(k, p); }
    seen.get(k)!.then((u) => { if (on) setUrl(u); }).catch(() => { if (on) setUrl(undefined); });
    return () => { on = false; };
  }, [id, outside]);
  return url ? <img className={className ?? "pic"} src={url} alt={alt ?? ""} /> : null;
}
