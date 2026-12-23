// Places in a text where values go: {{name}}.
export type FillTable = { head: string[]; num: boolean[]; rows: string[][] };
export type Fill = { values: Record<string, string>; tables?: Record<string, FillTable> };
export const slotsOf = (body: string) => [...new Set([...body.matchAll(/\{\{\s*([\w.-]+)\s*\}\}/g)].map((m) => m[1]))];
/** The only slot of a line: a table goes there. */
export const onlySlot = (text: string) => /^\s*\{\{\s*([\w.-]+)\s*\}\}\s*$/.exec(text)?.[1];
