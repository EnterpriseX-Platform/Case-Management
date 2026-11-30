// The user interface is in English. Screens wrap their text in t() so a
// translation layer can be added later without touching every page.
export const currentLang = () => "en";

export function t(s: string): string {
  return s;
}
