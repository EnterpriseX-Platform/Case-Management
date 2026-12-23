// Pages that begin with a greeting, a heading or a picture need no title above it.
import type { Screen } from "./api";

const OPENS = new Set(["greeting", "hero", "heading", "banner", "image"]);
export const opens = (sc?: Screen | null) => !!sc?.layout.rows[0]?.cols.some((c) => OPENS.has(c.widget));
