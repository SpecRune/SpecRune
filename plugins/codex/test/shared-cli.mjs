import { execFileSync } from "node:child_process";
import { cpSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { isAbsolute, join } from "node:path";
import { after } from "node:test";

export const supported = ["darwin", "linux"].includes(process.platform) && ["x64", "arm64"].includes(process.arch);
export const posixGoal = { skip: !supported && "当前平台不支持原生 Goal" };

// task plugins:test 传入本次构建。独立运行时也不依赖开发机已安装的 CLI 或仓库产物。
let binary = process.env.SPECRUNE_TEST_BIN;
let dir;
after(() => {
  if (dir) rmSync(dir, { recursive: true, force: true });
});
export function testCli() {
  if (!binary) {
    dir = mkdtempSync(join(realpathSync(tmpdir()), "codex-cli-"));
    binary = join(dir, process.platform === "win32" ? "specrune.exe" : "specrune");
    execFileSync("go", ["build", "-o", binary, "./cmd/specrune"], { cwd: new URL("../../../core/", import.meta.url) });
  }
  if (!isAbsolute(binary)) throw Error("SPECRUNE_TEST_BIN 必须是本次构建的绝对路径");
  return binary;
}

// 只复制发布清单中的源码。由 stage 提供的 lib 单独装配，避免使用旧构建。
export function copyPackage(pkg, withCore = true) {
  const root = new URL("../", import.meta.url);
  const { files } = JSON.parse(readFileSync(new URL("package.json", root)));
  for (const name of ["package.json", ...files]) {
    if (name !== "lib") cpSync(new URL(name, root), join(pkg, name), { recursive: true });
  }
  if (!withCore) return pkg;
  const lib = join(pkg, "lib");
  mkdirSync(lib, { recursive: true });
  for (const name of ["installer-core.mjs", "platforms.cjs"]) {
    cpSync(new URL("../../../npm/cli/lib/" + name, import.meta.url), join(lib, name));
  }
  return pkg;
}
