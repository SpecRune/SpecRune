import test from "node:test";
import assert from "node:assert/strict";

import { mkdirSync, mkdtempSync, unlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { createRepoRootResolver, projectDisabled } from "../plugin.js";

// 项目级禁用的统一判据：!isDir(root/.specrune) || exists(root/.specrune-disabled)。
// 判据本身是纯文件系统检查，可以真实执行——不像 .ts 扩展那样需要宿主加载器。
test("projectDisabled 覆盖非项目、标记禁用与删除恢复", () => {
  const root = mkdtempSync(join(tmpdir(), "specrune-dsh-disable-"));

  assert.equal(projectDisabled(root), true, "没有 .specrune/ 时必须禁用");

  mkdirSync(join(root, ".specrune"));
  assert.equal(projectDisabled(root), false, "已初始化且无标记时必须启用");

  const marker = join(root, ".specrune-disabled");
  writeFileSync(marker, "");
  assert.equal(projectDisabled(root), true, "存在 .specrune-disabled 时必须禁用");

  unlinkSync(marker);
  assert.equal(projectDisabled(root), false, "删除标记后必须恢复");
});

// 判据必须是 isDir 而不是 exists：同名文件不是初始化标记（与 Go/Pi/OpenCode 一致）。
test("projectDisabled 把 .specrune 文件当作非项目", () => {
  const root = mkdtempSync(join(tmpdir(), "specrune-dsh-disable-file-"));
  writeFileSync(join(root, ".specrune"), "not a directory");
  assert.equal(projectDisabled(root), true, ".specrune 是文件时必须禁用");
});

// 正结果缓存的是「从 cwd 找到的根」，不是「项目是否启用」。会话中途放上
// .specrune-disabled 必须立刻停注；删除标记后同一会话必须无需重启即可恢复。
test("repoRootFor 每轮复查禁用标记，缓存不掩盖中途变化", () => {
  const root = mkdtempSync(join(tmpdir(), "specrune-dsh-disable-cache-"));
  mkdirSync(join(root, ".specrune"));
  writeFileSync(join(root, ".specrune", "workflow.md"), "");

  const resolver = createRepoRootResolver({
    explicitRoot: undefined,
    sessionCwd: (session) => session.cwd,
  });
  assert.equal(resolver({ cwd: root }), root, "首次解析应命中项目");

  const marker = join(root, ".specrune-disabled");
  writeFileSync(marker, "");
  assert.equal(resolver({ cwd: root }), undefined, "缓存后放上标记仍必须停注");

  unlinkSync(marker);
  assert.equal(resolver({ cwd: root }), root, "删除标记后必须恢复");
});

// explicitRoot（宿主配置传入的 cwd）走独立分支，同样每轮复查。
test("repoRootFor 的 explicitRoot 分支每轮复查禁用标记", () => {
  const root = mkdtempSync(join(tmpdir(), "specrune-dsh-disable-explicit-"));
  mkdirSync(join(root, ".specrune"));

  const resolver = createRepoRootResolver({
    explicitRoot: root,
    sessionCwd: () => undefined,
  });
  assert.equal(resolver({}), root);

  const marker = join(root, ".specrune-disabled");
  writeFileSync(marker, "");
  assert.equal(resolver({}), undefined);

  unlinkSync(marker);
  assert.equal(resolver({}), root);
});
