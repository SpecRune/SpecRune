// 旧安装隔离和 status 需要定位历史数据目录，升级时保留其中的用户文件。

import { homedir } from "node:os";
import { join } from "node:path";

/** DSH 的 home 目录。DSH_HOME 权威；宿主没给时按桌面版的默认值回退。 */
export function dshHome() {
  const fromEnv = (process.env["DSH_HOME"] || "").trim();
  if (fromEnv) return fromEnv;
  const home = homedir();
  // 连家目录都取不到时不返回相对路径：那会把状态写进任意 cwd。
  return home ? join(home, ".dsh") : "";
}

/** 插件在 DSH home 下的私有根（状态与旧安装备份都在这里）。 */
export function specruneHome() {
  const home = dshHome();
  return home ? join(home, "specrune") : "";
}

/** 历史状态目录：`<DSH_HOME>/specrune/state`。取不到 home 时返回空串。 */
export function stateDir() {
  const root = specruneHome();
  return root ? join(root, "state") : "";
}
