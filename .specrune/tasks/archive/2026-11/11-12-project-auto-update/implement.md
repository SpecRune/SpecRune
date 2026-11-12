# 实施清单：project 安装自动跟随 CLI 升级（plugin-first 收敛版）

## 启动前检查

- [ ] 确认工作区没有正在进行的 `specrune update` / 安装器进程。
- [ ] 确认 `.specrune/.state/` 在 gitignore 内。
- [ ] 确认目标机器可复现：project `.version` 低于 npm 全局 CLI，且 `.specrune/.state/plugins/opencode.json` 的 `version` 也落后。

## 实施步骤

1. [ ] 新增 `core/internal/cli/autoupdate.go`：版本比较、状态读写（`.specrune/.state/auto-update.json`）、锁（`.lock`，30 分钟过期）、同版本去重。
2. [ ] 在 `hookserve.go` 的 `session.context` 处理前调用 `maybeTriggerAutoUpdate(repoRoot, a.Version)`；失败、锁占用、版本相等/降级/开发构建都直接返回，不能影响响应。
3. [ ] 实现 detached spawn：项目骨架执行当前可执行文件的 `update --yes`；插件升级扫描 `.specrune/.state/plugins/*.json`，按 PATH / 当前 exe 同级 bin 定位 `specrune-<adapter>`，执行 `install --scope project --dir <root>`；找不到安装器只写状态。
4. [ ] 子进程设置 `SPECRUNE_AUTO_UPDATE=0`，避免安装器再调 CLI 时递归触发。
5. [ ] 配置开关 `auto_update.enabled`（默认 true）接入检测入口；关闭时只写检测状态、不 spawn。
6. [ ] 插件可见性：OpenCode `plugins/opencode/src/plugin.ts` 与 Pi `plugins/pi/src/extension.ts` 读取 `.specrune/.state/auto-update.json`，在 `session.context` 的易变段追加结果/重启提示；不进稳定段。
7. [ ] 增加测试：Go 单测（版本判定、状态、锁、去重、hook 失败不影响响应）、插件测试（提示文案、`SPECRUNE_AUTO_UPDATE=0`）。
8. [ ] 更新规格：`cli-commands.md`（自动更新边界与现有命令复用）、`npm-distribution.md`（插件跟随与安装器定位）、注入链相关章节（易变段提示）。

## 验证命令

```powershell
go test ./core/...
node --test plugins/opencode/test/install.test.mjs plugins/pi/test/install.test.mjs
task lint
task test
```

手工复核：

```powershell
# 临时项目：旧 .version + 旧插件状态，跑 hook 帧
specrune hook-serve  # 送入 session.context 帧，观察 auto-update 状态文件与 spawned 命令
Get-Content .specrune\.state\auto-update.json
```

断言：`.version` 对齐、模板只更新未改文件、冲突保留、插件状态版本更新、第二次调用不重复 spawn、失败不影响响应。

## 风险文件与回滚点

- `core/internal/cli/hookserve.go`：每轮注入路径；检测失败必须完全吞掉。
- `core/internal/cli/autoupdate.go`：状态/锁/spawn；跨平台 detached 与路径定位。
- `plugins/opencode/src/plugin.ts` / `plugins/pi/src/extension.ts`：易变段文案与状态读取；不得改稳定段。
- 回滚点：移除 `maybeTriggerAutoUpdate` 调用即可停止自动升级；状态文件向后兼容，手动命令不受影响。
