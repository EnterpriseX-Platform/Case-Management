"use client";
// A picture kept as a file of the system: fetched with the reader's rights.
import { useEffect, useState } from "react";
import { fetchBlob, FileRef } from "@/lib/api";
import { appKey } from "@/lib/tenant";
import { usePathname } from "@/lib/nav";

const seen = new Map<string, Promise<string>>();
export default function Picture({ file, alt, className }: { file?: FileRef; alt?: string; className?: string }) {
  const [url, setUrl] = useState<string>();
  const id = file?.id, open = /^\/public(\/|$)/.test(usePathname()); // a page for everyone
  useEffect(() => {
    if (!id) return setUrl(undefined);
    let on = true;
    const k = (open ? "public" : appKey()) + "/" + id;
    if (!seen.has(k)) { const p = fetchBlob(open ? `/api/public/files/${id}` : `/api/files/${id}?preview=1`).then((b) => URL.createObjectURL(b)); p.catch(() => seen.delete(k)); seen.set(k, p); }
    seen.get(k)!.then((u) => { if (on) setUrl(u); }).catch(() => { if (on) setUrl(undefined); });
    return () => { on = false; };
  }, [id, open]);
  return url ? <img className={className ?? "pic"} src={url} alt={alt ?? ""} /> : null;
}
