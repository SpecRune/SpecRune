import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), "..", "..", "..");
// dsh 自 0.3.0 起是 DSH 标准组合包：没有 src/install.mjs，安装/更新/卸载归 DSH 插件管理器。
const HOSTS = ["claude", "codex", "opencode", "pi"];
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

test("dsh 不再带自定义安装器入口（标准组合包）", () => {
  assert.equal(existsSync(join(repoRoot, "plugins", "dsh", "src", "install.mjs")), false);
});
