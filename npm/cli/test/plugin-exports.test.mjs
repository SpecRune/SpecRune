import assert from "node:assert/strict";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), "..", "..", "..");
const HOSTS = ["claude", "codex", "dsh", "opencode", "pi"];
// 宿主入口只转发 createInstaller 的导出面：少一个名字，那个子命令在该宿主上就只剩 main 内部路由。
const COMMANDS = ["install", "uninstall", "status", "parse", "main"];

for (const host of HOSTS) {
  test(`${host} 安装器入口导出 createInstaller 的全部命令`, async () => {
    const entry = await import(pathToFileURL(join(repoRoot, "plugins", host, "src", "install.mjs")).href);
    for (const name of COMMANDS) {
      assert.equal(typeof entry[name], "function", `${host}: 缺少导出 ${name}`);
    }
    // upgrade 随 npm 全局包退场：入口多导出一个名字，旧调用方就会继续走那条死路。
    assert.equal(entry.upgrade, undefined, `${host}: 不得再导出 upgrade`);
  });
}
