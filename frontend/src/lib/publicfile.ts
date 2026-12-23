"use client";
// A picture or file of a page for everyone. In the preview of the designer the
// page is not public yet, and the preview has the session of a visitor: there
// the page around it reads the file, with the rights of who builds the app.
import { inDesigner } from "@lowcode/look/theme";
import { ApiError, fetchBlob } from "./api";
import { siteNow } from "./tenant";

type Wait = { yes: (b: Blob) => void; no: (e: Error) => void };
const waits = new Map<string, Wait[]>();
export type FileAnswer = { cmSiteFile: string; blob?: Blob };

function fromDesigner(id: string): Promise<Blob> {
  return new Promise((yes, no) => {
    waits.set(id, [...(waits.get(id) ?? []), { yes, no }]);
    window.parent.postMessage({ cmSiteFilePlease: id }, location.origin);
  });
}
if (inDesigner()) window.addEventListener("message", (e) => {
  if (e.origin !== location.origin || e.source !== window.parent || typeof e.data?.cmSiteFile !== "string") return;
  const { cmSiteFile: id, blob } = e.data as FileAnswer, all = waits.get(id) ?? [];
  waits.delete(id);
  all.forEach((w) => (blob ? w.yes(blob) : w.no(new ApiError(404, ""))));
});

export const publicFile = (id: string): Promise<Blob> => (inDesigner() && siteNow() ? fromDesigner(id) : fetchBlob(`/api/public/files/${encodeURIComponent(id)}`));
