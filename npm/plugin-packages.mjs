// 插件安装器包的 stage 源清单：源目录固定是 plugins/<source>，npm 包名以各自
// package.json 为准。publish 不读这里——它只消费 stage 写下的包清单，避免发布端
// 与仓库源码漂移。
import fs from "node:fs";
import path from "node:path";

export const PLUGIN_SOURCES = ["opencode", "pi", "dsh", "claude", "codex"];

export function readPluginManifests(repoRoot) {
  return PLUGIN_SOURCES.map((source) => {
    const dir = path.join(repoRoot, "plugins", source);
    const file = path.join(dir, "package.json");
    if (!fs.existsSync(file)) throw new Error(`缺少插件包清单：${file}`);

    let manifest;
    try {
      manifest = JSON.parse(fs.readFileSync(file, "utf8"));
    } catch (error) {
      throw new Error(`${file} 不是合法 JSON：${error.message}`);
    }
    if (!manifest.name) throw new Error(`${file} 缺少 name`);

    return { source, dir, manifest };
  });
}
