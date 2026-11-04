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
