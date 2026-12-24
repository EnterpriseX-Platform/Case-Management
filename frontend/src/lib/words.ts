// Names for people who do not know the inner keys of the system.
import { orgNames } from "@lowcode/core/orgs";
import { t } from "./i18n";
import { roleText } from "./app";
import { poolName } from "./extra";
import { isKey } from "./story";
import { RIGHTS } from "./persons";

/** The name of a role, or of the people of a unit; "" when it has only a key (agency-head), so that the caller says it in words. */
export function roleWords(role?: string): string {
  const pool = poolName(role, (code) => orgNames[code] ?? "", roleWords), x = roleText(role);
  return pool ?? (x && !isKey(x) ? x : role && RIGHTS[role] ? t(RIGHTS[role]) : "");
}
/** The same for a name the server already chose. */
export const nameWords = (x?: string) => (x && !isKey(x) ? x : "");

/** Roles by their names; those that have only an inner key are counted. */
export function sharedWith(roles: string[]): string {
  if (roles.includes("*")) return t("everyone");
  const names = roles.map(roleWords).filter(Boolean), rest = roles.length - names.length;
  return [...names, ...(rest ? [`${rest} ${t(rest === 1 ? "role without a name" : "roles without a name")}`] : [])].join(", ");
}
