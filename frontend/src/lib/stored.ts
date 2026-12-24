// Everything kept in the browser, for the page about cookies.
const TAB = "Until the tab is closed", OUT = "Until you sign out", STAY = "Until you clear it", YEAR = "One year", SESSION = "Until the browser is closed";
export const STORED: { key: string; why: string; need: boolean; keep: string }[] = [
  { key: "cm_…, cmidp (__Host-)", why: "Keeps you signed in", need: true, keep: OUT },
  { key: "cm_tenant", why: "Opens your organisation when an address does not name it", need: true, keep: SESSION },
  { key: "cm_lang", why: "The language you chose", need: false, keep: YEAR },
  { key: "cm.session", why: "Your name and roles, to show the right menus", need: true, keep: OUT },
  { key: "cm.until", why: "When the sign-in ends", need: true, keep: OUT },
  { key: "cm_oidc, cm.token, cm.pkce, cm.next", why: "Signing in through another service, and going back to the page you wanted", need: true, keep: TAB },
  { key: "cm.lastEmail", why: "Fills in your e-mail address the next time you sign in", need: false, keep: STAY },
  { key: "cm.side", why: "Whether the side menu is open", need: false, keep: STAY },
  { key: "cm.recent", why: "The pages you opened last, shown on the first page; only on this device", need: false, keep: STAY },
  { key: "cm.look", why: "Text size and light or dark", need: false, keep: STAY },
  { key: "cm.theme", why: "The colours of the organisation, so that a page does not change colour while it opens", need: false, keep: STAY },
  { key: "cm.public, cm.code", why: "A request you are filling in without signing in, and the code to follow it", need: true, keep: TAB },
  { key: "cm.exportCols, cm.explore.history", why: "Columns and searches you used before", need: false, keep: STAY },
  { key: "cm.roleNames", why: "The names your organisation gave its roles, so that a page need not wait for them", need: false, keep: TAB },
  { key: "cm.studio.dev", why: "Shows more detail in the Studio", need: false, keep: STAY },
  { key: "cm.flash, cm.queue", why: "Messages and the next item while you work through a list", need: true, keep: TAB },
  { key: "cm.inApp", why: "Which app you work in, so that its menu stays", need: false, keep: TAB },
  { key: "cm.lit", why: "Which list you opened a case from, to mark it in the menu", need: false, keep: TAB },
  { key: "cm.viewAs, cm.appDraft", why: "Looking at the system as another role, or at a draft", need: true, keep: TAB },
];
