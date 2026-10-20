# Codex 派发任务一致性验收（方案二）

Codex 父会话绑定 A 时，`dispatch --task B` 现在会拒绝。协调会话显式切换到 B 后才能为 B 派发。research 启动时还会核对父代理给出的预期任务与 Hook 的任务；不一致就停止任务相关读写。

## 实现范围

- `dispatch --codex` 显式启用严格检查；原生身份、`TRELLIS_CONTEXT_ID` 或 `--context-key` 解析为 Codex 时自动启用，省略 flag 也不能跨任务。
- 检查身份、有效绑定、任务记录及真实目录一致性后才进入共享 Dispatch。失败不编译、不写快照/底单、不改绑定或任务状态。
- 成功保持原单行摘要与底单格式。没有跨任务交接 JSON、`context compile --dispatch` 或全局 pending。
- 协调技能在派发成功后才启动 research，交付预期任务路径；research 先读完整 Hook，再核对真实目录，不能用显式路径覆盖另一 Hook 任务。
- `task start` 会绑定并激活任务，可能推进 planning/canceled 状态；命令和模板均不自动切换。

权威规格：[同任务契约](../../.specrune/spec/requirements/subagents.md#codex-dispatch-consistency)，实现规则：[code-spec](../../.specrune/spec/backend/codex-dispatch-consistency.md)。

## 已执行的验证

| 层级 | 结果 |
|---|---|
| Go 行为回归 | 三身份通道、覆盖与冲突、同任务等价路径、歧义/越界/symlink、损坏绑定、原始 status、失败零写入、非 Codex 兼容、help 均通过；先红后绿 |
| 实际 CLI 六案 | 显式/自动 A→B 拒绝、无身份拒绝、无绑定拒绝、缺省同 A 成功、显式切换 B 后成功；拒绝时整棵 `.specrune` 内容/mtime/目录指纹不变 |
| 真实 Codex 正常切换 | A→B 返回 1；父显式 start B 后派发成功；子收到 B，实际只在 B 写 `research/strict-switch.md`，证据卡 VERIFIED |
| 真实 Codex 启动竞态 | 派发 A 后故意切 B；子收到 Hook B、预期 A；读完整 Hook 后只解析目录即停止；A/B 均无 `strict-race.md` |
| 独立审查 | 初轮与环境登记/lint 增量复核通过 |
| 集中门禁 | 非缓存规格门禁、全量 Go、golangci-lint 通过；Go 命令均在 `core/` 执行 |

宿主为 `codex-cli 0.163.0`。使用前一项已经由用户信任的独立临时项目，实际 installer 更新项目模板，更新前后 Hook 定义逐字一致；没有修改宿主信任或全局配置。两个父会话及新建子会话均在原始运行记录中核对，未扫描无关对话。研究子代理读取完整落盘 Hook 的工具调用也已核对。

宿主验收之后只修正了错误文案的大写 lint 问题和测试环境变量登记，任务检查逻辑和角色模板没有变化。最终构建重新跑过六个 CLI 案例。两次构建的 SHA-256 分别记录在 [evidence.json](./evidence.json)，没有把不同构建混记成同一二进制。

## 检查边界

全量门禁在 `HEAD + 本任务改动` 的独立验证 worktree 运行。当前工作区另有五份预存安装更新改动（finish-work、Pi/OpenCode 插件、版本与模板哈希）；它们保留原样，没有并入本项提交。没有据此宣称包含这些预存改动的整个工作区通过全部检查。

既有 `TestSyncBufferConcurrentWriteRead` 在首次全量及定向重复时偶发未观察到中间状态；测试及生产缓冲代码均未改。上游基线十次定向确认通过，单次 `GOMAXPROCS=1` 验证通过，最终普通调度全量通过。此不稳定性保留记录，没有删除或跳过断言。

`go fix -diff ./...` 仍返回 25 份已有建议。与未改上游比较，移除绝对路径和 hunk 行号后完全相同；本次无新增建议，未混入现代化改写。

启动核对属于角色协议，不能阻止任意绕过流程的宿主 agent。Hook 交付后没有持续锁定父绑定；同任务不同主题的最新底单优先级、冻结快照及工作区隔离均未改变。未在真实 Windows 宿主运行。

## 复现

构建当前源码（仓库根执行）：

```bash
cd core
go build -trimpath -o /tmp/specrune-dispatch ./cmd/specrune
cd ..
```

先按 [宿主验收说明](../codex-host-acceptance.md) 建立隔离测试项目，并通过宿主正常界面明确信任 Hook；不要用业务项目代替。以下 `FIXTURE_ROOT` 指先前验收工具建立的临时根，里面应有 `project/`、`evidence/`、`prompts/` 以及测试规范 `acceptance.md`。

```bash
FIXTURE_ROOT=/tmp/specrune-codex-acceptance-...
python3 docs/codex-dispatch-consistency/reproduce.py prepare --root "$FIXTURE_ROOT" --binary /tmp/specrune-dispatch
python3 docs/codex-dispatch-consistency/reproduce.py cli --root "$FIXTURE_ROOT"
python3 docs/codex-dispatch-consistency/reproduce.py run --root "$FIXTURE_ROOT" --case switch
python3 docs/codex-dispatch-consistency/reproduce.py run --root "$FIXTURE_ROOT" --case race
```

脚本会更新该隔离项目的安装模板并新建测试任务；Hook 定义发生变化时停止，留给正常宿主信任流程。原始命令、事件、stderr、答案和退出码留在临时项目的 `evidence/strict-dispatch-*`，提交的证据使用占位路径。重复宿主运行须给 `--label` 新名字，以保留既有记录。
