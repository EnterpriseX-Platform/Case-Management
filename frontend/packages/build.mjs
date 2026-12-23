// npm run parts [-- --no-types] [part …]: makes packages out of the low-code
// parts that any React application can install: packages/dist/<part>. The
// styles and the Thai words are taken out of the application's own, so there
// is one source of each.
import { cpSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { createRequire } from "node:module";
import { PARTS } from "./parts.mjs";
import { classes, rules, used, without, write } from "./css.mjs";

const HERE = dirname(fileURLToPath(import.meta.url)), WEB = dirname(HERE), OUT = join(HERE, "dist");
const ts = createRequire(join(WEB, "package.json"))("typescript");
const args = process.argv.slice(2), types = !args.includes("--no-types");
const VERSION = JSON.parse(readFileSync(join(WEB, "package.json"), "utf8")).version;
const read = (f) => readFileSync(f, "utf8");
const files = (p) => readdirSync(join(HERE, p, "src")).filter((f) => /\.tsx?$/.test(f) && !f.endsWith(".d.ts"));

// what is asked for, and what that needs
const want = new Set(args.filter((a) => PARTS[a]));
if (!want.size) Object.keys(PARTS).forEach((p) => want.add(p));
for (const p of [...want]) PARTS[p].needs.forEach((n) => want.add(n));
const order = Object.keys(PARTS).filter((p) => want.has(p));

// ./Name becomes ./Name.js, which every bundler and node can follow
const withJs = (s) => s.replace(/(\bfrom\s*|\bimport\s*\(?\s*)(["'])(\.\.?\/[^"']+?)(["'])/g, (m, a, q, f, z) => (/\.(js|css|json)$/.test(f) ? m : `${a}${q}${f.replace(/\.tsx?$/, "")}.js${z}`));

const { TH } = await import(pathToFileURL(join(WEB, "src/lib/th.ts")).href);
const sheets = [...read(join(WEB, "src/app/layout.tsx")).matchAll(/import "\.\/(\w+)\.css"/g)].map((m) => m[1]).filter((n) => n !== "fonts" && n !== "look");
const all = rules(sheets.map((n) => read(join(WEB, `src/app/${n}.css`))).join("\n"));
const styles = {}; // rules of each part

for (const p of order) {
  const { about, needs, also = {} } = PARTS[p], to = join(OUT, p), src = files(p).map((f) => read(join(HERE, p, "src", f)));
  if (existsSync(to)) rmSync(to, { recursive: true });
  mkdirSync(to, { recursive: true });
  files(p).forEach((f, i) => {
    const js = ts.transpileModule(src[i], { fileName: f, compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext, jsx: ts.JsxEmit.ReactJSX, verbatimModuleSyntax: false } }).outputText;
    writeFileSync(join(to, f.replace(/\.tsx?$/, ".js")), withJs(js));
  });

  // styles: the values everything is drawn with stand in core
  const above = order.filter((x) => PARTS[x].needs.at(-1) === p).map((x) => classes(files(x).map((f) => read(join(HERE, x, "src", f)))));
  // a rule may join a class of this part with one that a part below it gives out
  const below = needs.flatMap((n) => files(n).map((f) => read(join(HERE, n, "src", f))));
  const mine = used(all, classes([...src, ...below]), (sel) => p === "core" && /^:root$|^html\[data-/.test(sel), above);
  styles[p] = needs.reduce((l, n) => without(l, styles[n]), mine);
  // what a choice of the look changes stands in look, whole: applyTheme() marks the page with the choices
  if (p === "core") {
    writeFileSync(join(to, "page.css"), "/* For a page that is all low-code: the bare elements. Leave it out where the page has its own. */\n" + write(used(all, { whole: new Set(), begin: [] }, (s) => !/^:root$|^html\[data-|#/.test(s))));
  }
  writeFileSync(join(to, "style.css"), needs.map((n) => `@import "@lowcode/${n}/style.css";\n`).join("") + write(styles[p]) + (p === "look" ? "\n" + read(join(WEB, "src/app/look.css")) : ""));

  // words: every text of the part that has a Thai one
  const said = new Set();
  src.forEach((s, i) => {
    const see = (n) => {
      if (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n)) said.add(n.text);
      else if (ts.isJsxText(n)) said.add(n.text.trim());
      ts.forEachChild(n, see);
    };
    see(ts.createSourceFile(files(p)[i], s, ts.ScriptTarget.ES2022));
  });
  const th = Object.fromEntries([...said].filter((w) => Object.hasOwn(TH, w)).sort().map((w) => [w, TH[w]]));
  writeFileSync(join(to, "th.js"), `${needs.map((n) => `import ${n} from "@lowcode/${n}/th";\n`).join("")}/** Thai words: addWords(th) */\nexport default ${`{ ${needs.map((n) => `...${n}, `).join("")}...${JSON.stringify(th, null, 1)} }`};\n`);
  writeFileSync(join(to, "th.d.ts"), "declare const th: Record<string, string>;\nexport default th;\n");

  const near = Object.fromEntries(needs.map((n) => [`@lowcode/${n}`, VERSION]));
  writeFileSync(join(to, "package.json"), JSON.stringify({
    name: `@lowcode/${p}`, version: VERSION, description: about, type: "module", license: "AGPL-3.0",
    exports: { "./style.css": "./style.css", ...(p === "core" ? { "./page.css": "./page.css" } : {}), "./package.json": "./package.json", "./*": { types: "./*.d.ts", default: "./*.js" } },
    sideEffects: ["*.css", ...(p === "flow" ? ["./Bpmn.js", "./DiagramEditor.js"] : [])],
    peerDependencies: { react: ">=19", ...near }, dependencies: also,
  }, null, 2) + "\n");
  if (existsSync(join(HERE, p, "README.md"))) cpSync(join(HERE, p, "README.md"), join(to, "README.md"));
}

let bad = 0;
if (types) {
  const base = ts.readConfigFile(join(WEB, "tsconfig.json"), ts.sys.readFile).config.compilerOptions;
  const { options } = ts.convertCompilerOptionsFromJson({ ...base, noEmit: false, declaration: true, emitDeclarationOnly: true, incremental: false, plugins: undefined, outDir: OUT, rootDir: HERE, types: ["react"], paths: Object.fromEntries(order.map((p) => [`@lowcode/${p}/*`, [`./packages/${p}/src/*`]])) }, WEB);
  const words = order.map((p) => join(HERE, p, "src", "vendor.d.ts")).filter(existsSync); // libraries that bring no types
  const roots = [...order.flatMap((p) => files(p).map((f) => join(HERE, p, "src", f))), ...words];
  const css = join(HERE, "css.d.ts");
  const prog = ts.createProgram(existsSync(css) ? [...roots, css] : roots, options);
  const r = prog.emit(undefined, (f, t) => { const m = /^(\w+)\/src\/(.+\.d\.ts)$/.exec(relative(OUT, f)); if (m && want.has(m[1])) writeFileSync(join(OUT, m[1], m[2]), withJs(t)); });
  const said = [...ts.getPreEmitDiagnostics(prog), ...r.diagnostics];
  bad = said.length;
  if (bad) console.error(ts.formatDiagnostics(said.slice(0, 40), { getCurrentDirectory: () => WEB, getCanonicalFileName: (f) => f, getNewLine: () => "\n" }));
}
for (const p of order) console.log(`${p}: ${files(p).length} files, ${Math.round(read(join(OUT, p, "style.css")).length / 1024)} KB of styles, ${Object.keys(JSON.parse(/\.\.\.(\{\n[\s\S]*\}) \}/.exec(read(join(OUT, p, "th.js")))?.[1] ?? "{}")).length} Thai words`);
process.exit(bad ? 1 : 0);
