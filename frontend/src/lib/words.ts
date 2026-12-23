// Names for people who do not know the inner keys of the system.
import { t } from "./i18n";
import { roleText } from "./app";
import { isKey } from "./story";

/** The name of a role; "" when it has only a key (agency-head), so that the caller says it in words. */
export const roleWords = (role?: string) => { const x = roleText(role); return x && !isKey(x) ? x : ""; };
/** The same for a name the server already chose. */
export const nameWords = (x?: string) => (x && !isKey(x) ? x : "");

/** Roles by their names; those that have only an inner key are counted. */
export function sharedWith(roles: string[]): string {
  if (roles.includes("*")) return t("everyone");
  const names = roles.map(roleWords).filter(Boolean), rest = roles.length - names.length;
  return [...names, ...(rest ? [`${rest} ${t("roles without a name")}`] : [])].join(", ");
}
