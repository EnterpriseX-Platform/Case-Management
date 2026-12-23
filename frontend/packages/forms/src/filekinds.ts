// Kinds of files a question may ask for. The server has the same list and
// looks at the file itself (backend/internal/app/formfilecheck.go).
import type { Field } from "@lowcode/core/types";

export const FILE_KINDS: { value: string; label: string; types: string[] }[] = [
  { value: "image", label: "Pictures (PNG, JPG …)", types: ["png", "jpg", "jpeg", "gif", "webp", "bmp", "tif", "tiff"] },
  { value: "pdf", label: "PDF", types: ["pdf"] },
  { value: "word", label: "Documents (Word …)", types: ["doc", "docx", "odt", "rtf"] },
  { value: "sheet", label: "Tables (Excel, CSV …)", types: ["xls", "xlsx", "ods", "csv"] },
  { value: "slides", label: "Slides (PowerPoint …)", types: ["ppt", "pptx", "odp"] },
  { value: "text", label: "Plain text", types: ["txt"] },
  { value: "zip", label: "ZIP", types: ["zip"] },
];
export type FileRule = Pick<Field, "accept" | "maxMB" | "max">;
/** The endings a question takes, among those the organisation accepts; undefined when nothing is said. */
export function typesOf(f?: FileRule, all?: string[]): string[] | undefined {
  if (!f?.accept?.length) return all;
  const own = FILE_KINDS.filter((k) => f.accept!.includes(k.value)).flatMap((k) => k.types);
  return all ? own.filter((x) => all.includes(x)) : own;
}
/** Why a file is not taken: its kind, its size, or that there are enough; undefined when it is. */
export function refused(f: FileRule | undefined, file: { name: string; size: number }, have: number, all?: string[]): "kind" | "size" | "number" | undefined {
  const types = typesOf(f, all), end = /\.([^.]+)$/.exec(file.name)?.[1].toLowerCase() ?? "";
  if (types && !types.includes(end)) return "kind";
  if (f?.maxMB && file.size > f.maxMB * (1 << 20)) return "size";
  return f?.max && have >= f.max ? "number" : undefined;
}
