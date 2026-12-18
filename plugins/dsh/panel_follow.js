// 「最近活跃仓库」状态文件：任务面板（panel/）据此自动跟随当前工作项目。

import { mkdirSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";

import { activeRepoFile } from "./state-dir.mjs";

// 独立成文件是为了让上游的 plugin.js 只留一行 import 与一处调用。
// 落点在 <DSH_HOME>/specrune/state（见 state-dir.mjs），与包目录解耦：
// 插件升级/重装会整体替换包目录，状态必须活在外面。
export function createActiveRepoRecorder(debug) {
  // 写者=本插件的逐轮注入链（last-write-wins），读者=panel 宿主半侧的
  // /specrune/projects。两边都从 state-dir 取同一个路径。
  const file = activeRepoFile();
  let last = "";
  return (repoRoot) => {
    // 每轮都调，别把盘写穿。
    if (!repoRoot || repoRoot === last || !file) return;
    try {
      mkdirSync(dirname(file), { recursive: true });
      writeFileSync(file, repoRoot + "\n", "utf8");
      last = repoRoot;
    } catch (err) {
      // 状态文件只是面板的跟随信号，写失败不该影响注入主链。
      debug(`记录活跃仓库失败：${err?.message || err}`);
    }
  };
}
