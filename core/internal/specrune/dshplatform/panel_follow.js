// 「最近活跃仓库」状态文件：任务面板（panel/）据此自动跟随当前工作项目。
//
// 独立成文件是为了让上游的 plugin.js 只留一行 import 与一处调用。
// 写者=本插件的逐轮注入链（last-write-wins），读者=panel 宿主半侧的
// /specrune/projects。同一棵中立目录内自包含，不跨包碰别的路径。
// 原子写 + 同值跳过：每轮都调，别把盘写穿。

import { mkdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";

export function createActiveRepoRecorder(moduleDir, debug) {
  const file = join(moduleDir, "state", "active-repo");
  let last = "";
  return (repoRoot) => {
    if (!repoRoot || repoRoot === last) return;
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
