// Standalone content check for the help library: `npm run check:help`.
// Zero new deps — transpiles lib/help/*.ts(x) on the fly with the existing
// `typescript` devDependency and runs:
//   1. lib/help/validate.ts (also enforced at import time in index.ts, which
//      makes `npm run build` fail on violations — this script is the fast path)
//   2. the exact export surface the pages rely on
//   3. a static render of every article body, exercising the render-time
//      limits asserted in lib/help/primitives.tsx (Steps ≤9, Table ≤5 cols,
//      header cells ≤24 chars, Figure caption ≤120)

import fs from "node:fs";
import path from "node:path";
import Module from "node:module";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const webRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const require = createRequire(path.join(webRoot, "package.json"));
const ts = require("typescript");

// Transpile .ts/.tsx to CommonJS when required (types erased, JSX → react-jsx).
const compile = (mod, filename) => {
  const src = fs.readFileSync(filename, "utf8");
  const out = ts.transpileModule(src, {
    fileName: filename,
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2019,
      jsx: ts.JsxEmit.ReactJSX,
      esModuleInterop: true,
    },
  });
  mod._compile(out.outputText, filename);
};
Module._extensions[".ts"] = compile;
Module._extensions[".tsx"] = compile;

// Resolve the "@/…" tsconfig path alias to the web root.
const origResolve = Module._resolveFilename;
Module._resolveFilename = function (request, ...rest) {
  if (typeof request === "string" && request.startsWith("@/")) {
    request = path.join(webRoot, request.slice(2));
  }
  return origResolve.call(this, request, ...rest);
};

const fail = (msg) => {
  console.error(`✗ check:help — ${msg}`);
  process.exit(1);
};

// 1. Import the library — index.ts runs validate.ts at import time and throws
//    on any content violation.
let help;
try {
  help = require(path.join(webRoot, "lib/help/index.ts"));
} catch (err) {
  fail(`content validation failed:\n${err instanceof Error ? err.message : err}`);
}

// 2. Export surface the pages rely on (preserved from the old lib/help.tsx,
//    plus the DC-S1 helpers).
const expected = [
  "ARTICLES",
  "CATEGORIES",
  "POPULAR_SLUGS",
  "getArticle",
  "getCategory",
  "articlesInCategory",
  "visibleCategories",
  "prevNext",
  "relatedArticles",
];
for (const name of expected) {
  if (!(name in help)) fail(`missing export "${name}" from lib/help`);
}
if (!Array.isArray(help.ARTICLES) || help.ARTICLES.length === 0) fail("ARTICLES is empty");
if (!Array.isArray(help.CATEGORIES) || help.CATEGORIES.length === 0) fail("CATEGORIES is empty");

// 3. Render every article body statically — trips the assertions inside
//    primitives.tsx (Steps/Table/Figure limits) exactly as `next build` would.
const React = require("react");
const { renderToStaticMarkup } = require("react-dom/server");
for (const a of help.ARTICLES) {
  try {
    const nodes = a.body !== undefined ? [a.body] : (a.sections ?? []).map((s) => s.body);
    renderToStaticMarkup(React.createElement(React.Fragment, null, ...nodes));
  } catch (err) {
    fail(`article "${a.slug}" failed to render: ${err instanceof Error ? err.message : err}`);
  }
}

// 4. Helper sanity: every article is reachable from a visible category, and
//    prevNext stays within the article's own category.
const visible = new Set(help.visibleCategories().map((c) => c.slug));
for (const a of help.ARTICLES) {
  if (!visible.has(a.category)) fail(`article "${a.slug}" belongs to a hidden category "${a.category}"`);
  const { prev, next } = help.prevNext(a.slug);
  for (const n of [prev, next]) {
    if (n && n.category !== a.category) fail(`prevNext("${a.slug}") crossed categories`);
  }
  if (help.relatedArticles(a.slug).length > 4) fail(`relatedArticles("${a.slug}") returned > 4`);
}

console.log(
  `✓ check:help — ${help.ARTICLES.length} articles across ${help.visibleCategories().length}/${help.CATEGORIES.length} visible categories; all validations, renders and helpers pass.`
);
