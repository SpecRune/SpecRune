// 整行删除指定注释；若它前后都是空行，连带删掉后面那个空行。
// 用法：node drop-comment.mjs <file> "<注释全文>" ["<注释全文>" ...]
import { readFileSync, writeFileSync } from "node:fs";

const [file, ...labels] = process.argv.slice(2);
if (!file || labels.length === 0) {
  console.error('用法：node drop-comment.mjs <file> "<注释全文>" ...');
  process.exit(2);
}
const src = readFileSync(file, "utf8");
const lines = src.split("\n");
const norm = (s) => s.replace(/\r$/, "").trim();
for (const label of labels) {
  const hits = lines.map((l, i) => [norm(l), i]).filter(([t]) => t === label.trim());
  if (hits.length !== 1) {
    console.log(`× ${file}: 「${label}」命中 ${hits.length} 处`);
    process.exit(1);
  }
  const i = hits[0][1];
  const prevBlank = i > 0 && norm(lines[i - 1]) === "";
  const nextBlank = i + 1 < lines.length && norm(lines[i + 1]) === "";
  lines.splice(i, prevBlank && nextBlank ? 2 : 1);
  console.log(`✓ ${file}: 删第 ${i + 1} 行${prevBlank && nextBlank ? "（连同后一个空行）" : ""}`);
}
writeFileSync(file, lines.join("\n"));
