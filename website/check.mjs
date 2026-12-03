import fs from "node:fs";
import path from "node:path";

const root = process.argv[2] || "website";
const html = fs.readFileSync(path.join(root, "index.html"), "utf8");
const js = fs.readFileSync(path.join(root, "app.js"), "utf8");

const used = [...html.matchAll(/data-i18n="([^"]+)"/g)].map((m) => m[1]);

// 提取两套语言对象的键：以 "    <locale>: {" 开头到下一个顶层对象。
const blocks = {};
for (const locale of ["en", "zh-Hans"]) {
  const plain = js.indexOf(`    ${locale}: {`);
  const quoted = js.indexOf(`    "${locale}": {`);
  const start = plain >= 0 ? plain : quoted;
  if (start < 0) throw new Error(`missing locale ${locale}`);
  const end = js.indexOf("\n    },", start);
  const body = js.slice(start, end);
  blocks[locale] = new Set([...body.matchAll(/^\s{6}(\w+):/gm)].map((m) => m[1]));
}

const problems = [];
for (const locale of Object.keys(blocks)) {
  const missing = [...new Set(used)].filter((key) => !blocks[locale].has(key));
  if (missing.length) problems.push(`${locale} missing: ${missing.join(", ")}`);
}
const en = blocks["en"];
const zh = blocks["zh-Hans"];
for (const key of en) if (!zh.has(key)) problems.push(`zh-Hans missing key: ${key}`);
for (const key of zh) if (!en.has(key)) problems.push(`en missing key: ${key}`);

if (problems.length) {
  console.error(problems.join("\n"));
  process.exit(1);
}
console.log(`website i18n ok: ${used.length} used keys, ${en.size} per locale`);
