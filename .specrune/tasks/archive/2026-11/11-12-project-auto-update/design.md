# 设计：project 安装自动跟随 CLI 升级（plugin-first 收敛版）

## 架构与边界

改动收敛为三块，Go CLI 只加一个 hook 触发点：

1. **触发（最小 Go 改动）**：`hook-serve` 处理 `session.context` 前调用 `maybeTriggerAutoUpdate`。只做版本比较、同版本去重、写状态/锁、detached spawn，不执行升级逻辑。
2. **执行（复用现有命令）**：
   - 项目骨架：spawn 当前 CLI 的 `specrune update --yes`。
   - 宿主插件：扫描 `.specrune/.state/plugins/*.json`，对落后的 adapter 找到 `specrune-<adapter>`，spawn `install --scope project --dir <root>`。
3. **可见性（插件模板）**：OpenCode / Pi 插件读取 `.specrune/.state/auto-update.json`，在下一轮**易变段**提示升级结果与「重启宿主后插件生效」；不改 `doctor`。

不改 `update` 主流程，不新增 CLI 命令，不改 `doctor` 输出。升级动作仍是用户已经能手动执行的命令，自动路径只是把它们串起来。

## 数据流与契约

`.specrune/.state/auto-update.json`：

```json
{
  "schema": 1,
  "lastCheckedVersion": "0.9.4",
  "lastRunVersion": "0.9.4",
  "lastRunAt": "2026-11-12T10:00:00+08:00",
  "result": "started",
  "projectBefore": "0.9.3",
  "plugins": [{ "adapter": "opencode", "from": "0.9.3" }]
}
```

- `lastCheckedVersion` 在触发时原子写入，阻止同一 CLI 版本重复 spawn。
- `lastRunVersion` 在执行结束时由插件或下一次检测写入；同一版本失败不自动重试。
- 锁 `.specrune/.state/auto-update.lock` 记录 pid/版本/时间，30 分钟过期。
- 升级日志写 `.specrune/.state/auto-update.log`，插件读取尾部用于提示。

`hook-serve` 的检测入口：

```
session.context
  -> maybeTriggerAutoUpdate(repoRoot, cliVersion)
     -> 读 .version、.state/plugins/*.json
     -> CompareVersions(cli, project) > 0 ?
     -> 读状态，lastCheckedVersion == cli ? 返回
     -> 原子写 lastCheckedVersion + 抢锁
     -> spawn detached:
          specrune update --yes
          specrune-<adapter> install --scope project --dir <root>
     -> 立即返回当前轮
```

## 执行流程

1. `session.context` 进入时检测；失败、锁占用、版本相等/降级/开发构建都直接返回，不影响注入。
2. 项目骨架落后：spawn `specrune update --yes`。`--yes` 跳过确认；非交互下冲突文件跳过、迁移按备份执行，符合「安全自动」。
3. 插件落后：对每个 `.state/plugins/<adapter>.json` 比较 `version`；找到安装器后 spawn `install --scope project --dir <root>`。安装器默认「状态哈希匹配才覆盖」，不加 `--force`。
4. 安装器找不到：不 spawn，写状态 `skipped` 与建议命令。
5. 升级进程独立于 hook 生命周期（detached + unref）；hook 只负责点火。

## 安全与并发

- hook 检测只读小文件，成本在注入预算内；spawn 后立即返回。
- 锁 + 状态原子写防止多轮/多会话重复触发。
- 自动升级不覆盖用户改过的文件：`update --yes` 的非交互冲突跳过；安装器不加 `--force`。
- 自动升级进程设置 `SPECRUNE_AUTO_UPDATE=0`，安装器再调 CLI 时不会递归触发。
- 失败只写状态与日志，不向 hook 响应返回错误。

## 兼容与迁移

- 存量 0.9.3 插件写死的二进制路径如果被 npm 全局升级替换（同一全局路径），下次会话就会用到 0.9.4 的 `hook-serve`，触发自动升级；如果路径指向 npx 缓存或项目本地 `node_modules`，不会自动更新，只能提示手动重装。
- 0.9.3 的 project 状态文件已有 `version` 与 `files[].sha256`，安装器可安全判断插件文件是否被用户改过。
- 插件文件更新后需重启宿主才加载；状态与下一轮易变段必须明确提示。

## 可见性

- 插件在 `session.context` 的易变段追加一行：升级已启动/完成、需要重启宿主、失败时的手工命令。
- 不改 `doctor`；`.specrune/.state/auto-update.log` 保留最近一次执行摘要供排障。
- 手工入口仍是现有命令：`specrune update`、`specrune-<adapter> install --scope project`。

## 测试策略

- Go 单测：版本判定、状态读写、锁过期、同版本去重、hook 入口失败不影响响应。
- 安装器测试：复用现有 `reconcileFiles`；新增 fake adapter 的「状态落后 → 触发安装」路径。
- 集成测试：旧 project + fake 旧插件状态，调用 `hook-serve session.context`，断言 spawned 命令与状态文件；第二次调用不重复 spawn。
- 插件测试：易变段提示文案、`SPECRUNE_AUTO_UPDATE=0` 禁用。

## 备选方案

- **新增 CLI auto-update 命令**：否决。用户要求 CLI 尽量不改；现有 `update` 与安装器命令已足够。
- **CLI 内置插件模板**：否决。扩展包模型、双份维护。
- **每次 CLI 启动同步升级**：否决。命令延迟不可控。
- **后台常驻进程**：否决。与 per-call 注入架构冲突。
- **只提示手动升级**：否决。不满足自动目标。

## 风险与回滚

- 旧插件路径未被替换时无法自动：明确提示手动重装一次，不假装成功。
- 插件文件更新后需重启宿主：提示兜住。
- hook spawn 失败或锁残留：状态记录 + 30 分钟过期，不影响宿主。
- 回滚：移除 `maybeTriggerAutoUpdate` 调用即可停止自动升级；状态文件向后兼容，不阻塞手动命令。
