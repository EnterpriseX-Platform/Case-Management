// What only the look designer asks of the system around. Give it as
// configure({ "look:kept": …, "look:page": … }).
import { ask } from "@lowcode/core/host";
import type { Theme } from "./theme";

export type KeptLook = { id: string; name: string; theme: Theme; by: string };
export type Looks = { all: () => Promise<KeptLook[]>; keep: (name: string, theme: Theme) => Promise<KeptLook>; drop: (id: string) => Promise<unknown> };
export const looksOf = () => ask<Looks>("look:kept");
/** The address of a page to look at. */
export const pageOf = (path: string) => ask<(p: string) => string>("look:page")?.(path) ?? path;
