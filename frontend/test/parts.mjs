// Lets node find the low-code parts (@lowcode/…) the way tsconfig.json does.
import { register } from "node:module";
const hook = `export const resolve = (s, c, next) => {
  const m = /^@lowcode\\/(\\w+)\\/(\\w+)$/.exec(s);
  return next(m ? new URL("packages/" + m[1] + "/src/" + m[2] + ".ts", ${JSON.stringify(new URL("../", import.meta.url).href)}).href : s, c);
};`;
register("data:text/javascript," + encodeURIComponent(hook));
