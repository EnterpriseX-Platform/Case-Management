// What the server says about lists, and about choices taken from them, in the
// language of the screen.
import { t } from "./i18n.ts";

const SAID: [RegExp, string][] = [
  [/^(.+): "(.*)" is not in the list$/, "{1}: “{2}” is not in the list"],
  [/^(.+): "(.*)" cannot be chosen \(any more\)$/, "{1}: “{2}” cannot be chosen any more"],
  [/^(.+): "(.*)" does not belong to what was chosen above it$/, "{1}: “{2}” does not belong to what was chosen before it"],
  [/^(.+): its list is not there any more$/, "{1}: its list is not there any more"],
  [/^(.+): choose the list its choices come from$/, "{1}: choose the list its choices come from"],
  [/^(.+): choose again which field its choices depend on$/, "{1}: choose again which field its choices depend on"],
  [/^(.+): choose again where its first value comes from$/, "{1}: choose again what it starts with"],
  [/^the list is used in (.+): switch off its entries instead$/, "The list is used in “{1}”. Switch off its entries instead."],
  [/^the column "(.*)" needs its choices$/, "The column “{1}” needs its choices"],
  [/^there is already a column "(.*)"$/, "There is already a column called “{1}”"],
  [/^column (\d+) needs a name$/, "Column {1} needs a name"],
  [/^(.+): "(.*)" does not fit the column "(.*)" any more: change it first$/, "{1}: “{2}” does not fit the column “{3}” any more. Change it first."],
  [/^a list has at most (\d+) entries$/, "A list has at most {1} entries"],
];

/** An error of the server in words; one it does not know comes back as it is. */
export function listError(message = ""): string {
  const s = message.replace(/^(?:invalid request|conflict|invalid|not allowed): /, "");
  for (const [re, text] of SAID) { const m = re.exec(s); if (m) return t(text).replace(/\{(\d)\}/g, (_, i) => (m[Number(i)] ?? "").replace(/\\(["\\])/g, "$1")); }
  const known = t(s);
  return known !== s ? known : message;
}
