import test from "node:test";
import assert from "node:assert/strict";

import { existsSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const pkg = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

test("package.json 暴露正确的包名、入口与 Node 下限", () => {
  assert.equal(pkg.name, "specrune-dsh-host");
  assert.equal(pkg.version, "0.1.0");
  // 插件包走独立分发；private 会让 npm publish 直接拒绝。
  assert.ok(!pkg.private, "安装器包不能声明 private");
  assert.equal(pkg.type, "module");
  assert.equal(pkg.bin["specrune-dsh"], "bin/specrune-dsh.mjs");
  assert.equal(pkg.engines.node, ">=20");
  // 插件自带 CLI：source 里写当前 tag 的兼容范围，stage 会重写为 ^<tag>。
  assert.equal(pkg.dependencies.specrune, "^0.8.3");
  assert.equal(pkg.scripts.test, "node --test");
  // 安装器从包根读 agents/ 与 locale/，files 白名单漏掉它们时，
  // npm pack / 全局安装出来的包会在装到一半时报 ENOENT。
  for (const rel of [
    "bin",
    "src",
    "agents",
    "plugin.js",
    "locate.js",
    "panel_follow.js",
    "locale",
    "panel",
  ]) {
    assert.ok(pkg.files.includes(rel), `files 清单缺 ${rel}`);
  }
});

test("宿主桥资产与 locale 都在包里", () => {
  for (const rel of [
    "plugin.js",
    "locate.js",
    "panel_follow.js",
    "locale/en.json",
    "locale/zh.json",
    "agents/specrune-check.md",
    "agents/specrune-implement.md",
    "agents/specrune-research.md",
    "panel/package.json",
    "panel/lib/client.js",
    "panel/lib/index.js",
    "panel/locale/en.json",
    "panel/locale/zh.json",
  ]) {
    assert.ok(existsSync(join(PKG_ROOT, ...rel.split("/"))), `缺资产 ${rel}`);
  }
  const plugin = readFileSync(join(PKG_ROOT, "plugin.js"), "utf8");
  assert.match(plugin, /from "\.\/locate\.js"/);
  assert.match(plugin, /from "\.\/panel_follow\.js"/);

  const en = JSON.parse(readFileSync(join(PKG_ROOT, "locale", "en.json"), "utf8"));
  const zh = JSON.parse(readFileSync(join(PKG_ROOT, "locale", "zh.json"), "utf8"));
  assert.equal(en.meta.title, "SpecRune Host Bridge");
  assert.equal(zh.meta.title, "SpecRune 宿主桥");
});

// 定位链的档位顺序是安全属性：中立目录自带 CLI 必须排在 SPECRUNE_BIN 之后、
// npm 平台包之前。顺序被回退时运行期只会静默用到另一代 CLI，不会有异常可抓。
test("locate.js 的定位链含同目录 bin 档且顺序正确", () => {
  const src = readFileSync(join(PKG_ROOT, "locate.js"), "utf8");
  const body = src.slice(src.indexOf("export function locateSpecruneBinary()"));
  const envAt = body.indexOf('process.env["SPECRUNE_BIN"]');
  const bundledAt = body.indexOf("locateViaBundledBinary()");
  const npmAt = body.indexOf("locateViaNpmPackage()");
  assert.ok(envAt >= 0, "locate 链缺 SPECRUNE_BIN 档");
  assert.ok(bundledAt > envAt, "同目录 bin 档必须排在 SPECRUNE_BIN 之后");
  assert.ok(npmAt > bundledAt, "npm 平台包档必须排在同目录 bin 档之后");
  assert.match(src, /join\(dirname\(fileURLToPath\(import\.meta\.url\)\), "bin", binName\)/);
});

test("面板 specruneExe 含中立目录 bin 档且顺序正确", () => {
  const src = readFileSync(join(PKG_ROOT, "panel", "lib", "index.js"), "utf8");
  const body = src.slice(src.indexOf("const specruneExe = () => {"));
  const envAt = body.indexOf("process.env.SPECRUNE_BIN");
  const bundledAt = body.indexOf("locateViaBundledBinary()");
  const npmAt = body.indexOf("locateViaNpmPackage()");
  assert.ok(envAt >= 0, "面板定位链缺 SPECRUNE_BIN 档");
  assert.ok(bundledAt > envAt, "面板的同目录 bin 档必须排在 SPECRUNE_BIN 之后");
  assert.ok(npmAt > bundledAt, "面板的 npm 平台包档必须排在同目录 bin 档之后");
  // panel/lib → 中立目录：向上两级 + bin。
  assert.match(src, /"\.\.",\s*"\.\.",\s*"bin"/);
});
