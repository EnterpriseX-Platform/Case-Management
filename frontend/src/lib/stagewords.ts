import type { StageDef } from "./api";

/** The stages as they stand now, with the names and colours that were edited.
 * Which steps belong to a stage is never taken from the edited copy. */
export const withWords = (now: StageDef[], edited: StageDef[]): StageDef[] => now.map((x) => {
  const y = edited.find((s) => s.key === x.key);
  return y ? { ...x, name: y.name, nameEn: y.nameEn, color: y.color, publicName: y.publicName } : x;
});
