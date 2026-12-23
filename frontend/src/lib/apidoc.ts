// Reads the description of the API of an app (OpenAPI 3.1, made by the
// server from the app itself) into what the page "Connect other systems" shows.

export type S = {
  $ref?: string; title?: string; description?: string; type?: string | string[]; format?: string; enum?: unknown[]; const?: unknown;
  properties?: Record<string, S>; required?: string[]; items?: S; minimum?: number; maximum?: number; minLength?: number; maxLength?: number; pattern?: string; maxItems?: number;
  "x-kind"?: string; "x-help"?: string; "x-unit"?: string; "x-required"?: string; "x-choices"?: { value: string; label: string }[];
  "x-when"?: { any?: boolean; rules: { field: string; op: string; value?: string }[] };
};
export type DocStep = { node: string; name: string; role?: string; first?: boolean; closed?: string; answer?: string; outcomes?: { field: string; value: unknown; name: string }[]; sendBack?: { node: string; name: string }[] };
export type DocType = { key: string; name: string; version: number; canOpen: boolean; open?: string; data?: string; stages?: { key: string; name: string }[]; steps: DocStep[] | null; messages?: { name: string; step: string }[] };
type Op = { summary: string; description?: string; tags?: string[]; requestBody?: { content: Record<string, { examples?: Record<string, { summary: string; value: unknown }> }> } };
export type Doc = {
  info: { title: string; version: string }; servers: { url: string }[]; paths: Record<string, Record<string, Op>>; webhooks: Record<string, Record<string, Op>>;
  components: { schemas: Record<string, S> }; "x-case-types": DocType[];
};

export type Need = "yes" | "sometimes" | "no";
export type FieldRow = { path: string; key: string; label: string; depth: number; kind: string; need: Need; s: S };

/** The schema a reference leads to. */
export const follow = (d: Doc, ref?: string): S | undefined => ref ? d.components.schemas[ref.replace("#/components/schemas/", "")] : undefined;

const KIND: Record<string, string> = { boolean: "checkbox", number: "number", integer: "number", array: "list", object: "group" };
const kindOf = (s: S) => s["x-kind"] ?? (s.format === "date" ? "date" : s.$ref?.endsWith("/FileRef") ? "file" : KIND[String(s.type)] ?? "text");

/** The questions of a schema in their order, columns of a table under it. */
export function fieldRows(d: Doc, s?: S, depth = 0, above = ""): FieldRow[] {
  return Object.entries(s?.properties ?? {}).flatMap(([key, f]) => {
    const need: Need = s?.required?.includes(key) ? "yes" : f["x-required"] ? "sometimes" : "no", path = above + key;
    const row: FieldRow = { path, key, label: f.title ?? key, depth, kind: kindOf(f), need, s: f };
    const inner = kindOf(f) === "table" ? f.items : kindOf(f) === "points" ? f : undefined;
    return [row, ...(inner ? fieldRows(d, inner, depth + 1, path + ".") : [])];
  });
}

/** The limits of an answer, in signs that need no language. */
export function limits(s: S): string {
  const out: string[] = [];
  if (s.minimum !== undefined && s.maximum !== undefined) out.push(`${s.minimum} – ${s.maximum}`);
  else if (s.minimum !== undefined) out.push(`≥ ${s.minimum}`);
  else if (s.maximum !== undefined) out.push(`≤ ${s.maximum}`);
  if (s["x-unit"]) out.push(s["x-unit"]);
  return out.join(" ");
}

export const SECRET = "$SECRET";
const quoted = (x: string) => `'${x.replaceAll("'", `'\\''`)}'`;

/** A request as people try it in a terminal; the secret is put in by whoever runs it. */
export function curl(d: Doc, method: string, path: string, body?: unknown): string {
  const lines = [`curl${method === "GET" ? "" : ` -X ${method}`} "${d.servers[0].url + path}"`, `-H "Authorization: Bearer ${SECRET}"`];
  if (body !== undefined) lines.push(`-H 'Content-Type: application/json'`, `-d ${quoted(JSON.stringify(body, null, 2))}`);
  return lines.join(" \\\n  ");
}

/** The ready example of a call whose name among the examples is this. */
export function example(d: Doc, path: string, schema?: string): unknown {
  const name = schema?.replace(/^#\/components\/schemas\/(Open|Answer)_/, "");
  return name === undefined ? undefined : d.paths[path]?.post?.requestBody?.content["application/json"]?.examples?.[name]?.value;
}

/** Calls that do not belong to one case type, for the list at the end. */
export const otherCalls = (d: Doc) => Object.entries(d.paths).flatMap(([path, item]) => Object.entries(item).filter(([m]) => m !== "parameters").map(([m, op]) => ({ method: m.toUpperCase(), path, op })))
  .filter((x) => !(x.method === "POST" && (x.path === "/cases" || x.path === "/work/{id}/complete")) && !x.path.startsWith("/inbound/"));
