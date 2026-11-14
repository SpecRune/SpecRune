import test from "node:test";
import assert from "node:assert/strict";

import { existsSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const pkg = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

test("package.json 暴露 specrune-panel 的两个半侧入口", () => {
  assert.equal(pkg.name, "specrune-panel");
  // 0.2.0：ModuleLoader 的 rev 与缓存可能挂在版本上，内容变了要跟着走。
  assert.equal(pkg.version, "0.2.0");
  // 发布留到后续，但 private 会让 npm publish 直接拒绝；与其他插件包保持一致。
  assert.ok(!pkg.private, "面板包不能声明 private");
  assert.equal(pkg.type, "module");
  assert.equal(pkg.main, "lib/index.js");
  assert.equal(pkg.exports["."].default, "./lib/index.js");
  assert.equal(pkg.exports["./client"].default, "./lib/client.js");
  // DSH 读包清单与 locale 都走子路径导出，漏一项就会在宿主侧解析失败。
  assert.equal(pkg.exports["./package.json"], "./package.json");
  assert.equal(pkg.exports["./locale/*.json"], "./locale/*.json");
});

test("dsh.client 声明浏览器半侧的加载契约", () => {
  assert.ok(pkg.dsh?.client, "缺 dsh.client：DSH 不会把本包当客户端插件加载");
  assert.equal(pkg.dsh.client.platform, "web");
  assert.ok(Array.isArray(pkg.dsh.client.inject) && pkg.dsh.client.inject.length > 0);
});

test("双半侧与 locale 资产齐全", () => {
  for (const rel of [
    "lib/index.js",
    "lib/client.js",
    "locale/en.json",
    "locale/zh.json",
    "README.md",
  ]) {
    assert.ok(existsSync(join(PKG_ROOT, ...rel.split("/"))), `缺资产 ${rel}`);
  }

  const host = readFileSync(join(PKG_ROOT, "lib", "index.js"), "utf8");
  assert.match(host, /export function apply\(ctx\)/);
  assert.match(host, /svc\.webServer\.register\(/);

  const client = readFileSync(join(PKG_ROOT, "lib", "client.js"), "utf8");
  assert.match(client, /window\.__ModuleLoader__\.load\(/);
  assert.match(client, /id: "specrune-panel"/);

  const en = JSON.parse(readFileSync(join(PKG_ROOT, "locale", "en.json"), "utf8"));
  const zh = JSON.parse(readFileSync(join(PKG_ROOT, "locale", "zh.json"), "utf8"));
  assert.equal(en.meta.title, "SpecRune Workspace");
  assert.equal(zh.meta.title, "SpecRune 工作区");
});
