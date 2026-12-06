// 把 deletions.log 按路径前缀切成三份，供三个评审子代理并行读。
import { readFileSync, writeFileSync, mkdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const parts = {
  A: (p) => p.startsWith("core/internal/specrune/"),
  B: (p) =>
    p.startsWith("core/") &&
    !p.startsWith("core/internal/specrune/") &&
    !p.startsWith("core/.golangci.yml"),
  C: (p) => !parts.A(p) && !parts.B(p),
};

const text = readFileSync(join(here, "deletions.log"), "utf8");
const sections = text.split(/^(?=## )/m).filter((s) => s.startsWith("## "));
const out = { A: [], B: [], C: [] };
const stats = { A: [0, 0], B: [0, 0], C: [0, 0] };
for (const s of sections) {
  const path = s.match(/^## (\S+)/)[1];
  const key = parts.A(path) ? "A" : parts.B(path) ? "B" : "C";
  out[key].push(s);
  stats[key][0] += 1;
  stats[key][1] += (s.match(/^-/gm) ?? []).length;
}
mkdirSync(join(here, "review"), { recursive: true });
for (const key of Object.keys(out)) {
  const file = join(here, "review", `deletions-${key}.log`);
  writeFileSync(file, out[key].join(""), "utf8");
  console.log(key, join("review", `deletions-${key}.log`), `files=${stats[key][0]}`, `removedLines=${stats[key][1]}`);
}
