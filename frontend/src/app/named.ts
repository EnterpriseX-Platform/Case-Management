/** The name of what an address asks for by its id or by its name; undefined when it is none of these.
 *  Rights, rounds and figures are kept by name: a word nobody knows counts as open there, or as nothing at all. */
export const nameIn = <T extends { key: string }>(ref: string, all: T[], idOf: (x: T) => string | undefined): string | undefined =>
  (ref ? all.find((x) => x.key === ref) ?? all.find((x) => idOf(x) === ref) : undefined)?.key;
