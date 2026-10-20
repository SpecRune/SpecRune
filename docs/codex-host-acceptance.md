# Codex 真实宿主验收（2026-10-18）

本轮在 Linux x86_64、`codex-cli 0.163.0` 上实际运行 Codex 父子会话，完成了信任、上下文注入、父子身份、长输出恢复、研究报告和异常降级验收。发现并修复两处 Codex 输出问题：编译失败的具体诊断未进入子代理上下文；implement/check 在任务目录失效时被错误描述为 research 概览。

代码基线为 `a7a1cea03ed49719dc190631cce4657d6f17fa10`，本报告随两处修复提交。正常路径在该基线上运行；两个失败场景分别在修复前后重跑。结论限定于上述宿主版本、当前模型配置和本地执行模式。

## 结果

| 案例 | 结果 | 实际证据 |
|---|---|---|
| 项目 Hook 尚未信任 | PASS（负向案例） | 模型与实际 developer 消息均无 SpecRune 注入；该项目无 Hook 信任记录。项目自身已被宿主标记 trusted，不能把两层信任混为一谈 |
| 用户正常信任三个 Hook 后 | PASS | SessionStart 项目入口与 UserPromptSubmit 的 `no_task` 提示出现在真实会话中 |
| 恢复任务 A 的父会话 | PASS | 新一轮提示显示 `host-probe-a (in_progress)`，启动入口仍正常 |
| A/B 两个父会话，各三个角色 | PASS | 六个子代理均收到各自角色和父任务；A/B 唯一标记未串用。子代理 thread id 与父会话不同，直接 `task current` 均返回无绑定（退出 1、空输出） |
| 长输出 | PASS | 宿主将 5866 tokens 的输出缩为预览并给出完整文件路径；中部 token 不在预览、存在于完整文件，子代理实际读取该文件并返回正确 token |
| 有任务 research | PASS | A/B 各写出一份平铺 Markdown 报告，头部含有效 `status/sources/revision`，返回路径真实存在 |
| 无任务 research | PASS | 收到 `(none; research overview only)`，完成独立调查，无该子代理的任务报告写入 |
| 缺失必需 manifest 引用 | PASS | `dropped=1` 和缺失路径进入上下文；子代理确认依赖缺失并停止，不虚构需求 |
| 无活跃任务导致编译失败 | FAIL → PASS | 原输出只有 `systemMessage`，子代理看不到具体错误；修复后实际收到 `Context status: unavailable` 和原始诊断，并停止实现 |
| 活跃任务目录失效 | FAIL → PASS | 原 implement 输出误标 research 概览；修复后为 `(none; required task unavailable)`，失效目录警告保留，子代理停止 |

测试项目位于 `/tmp/specrune-codex-acceptance-2s6k7o5e/project`。原始事件、回答、命令、审计输出及构建 hash 保留于其相邻 `evidence/` 目录。仓库内保留经过筛选的 [运行证据](codex-host-acceptance/evidence.json) 和 [复现脚本](codex-host-acceptance/reproduce.py)。证据只摘录本次测试会话，不包含认证信息或完整用户配置。

## 两处修复

1. `SubagentStart` 编译失败或超时且无成功内容时，继续返回 `systemMessage`，另在 `hookSpecificOutput.additionalContext` 中交付 unavailable 状态、同一错误与向父代理索取任务路径的指引。保持正常 JSON 与退出码 0；有独立成功内容时仍原样保留。
2. 无有效任务的编译结果按角色标识：research 保留概览提示；implement/check 明确所需任务不可用。共享编译器的警告和裁剪状态继续交付。

对应契约为 `req:subagents#codex-subagent-failure-context` 与 `req:subagents#codex-empty-task-label`。修复仅涉及 Codex 输出适配、测试及相应规格，未扩展 CLI 参数或数据格式。

定位第一处问题时，在临时测试目录短暂使用审计包装器：它调用原二进制，原样转发 stdout/stderr，记录实际事件类型、会话 ID、角色和输出；不保存用户 prompt。实际捕获的 SubagentStart 返回退出码 0、仅含 `systemMessage` 的 JSON。包装器在案例结束后恢复；正向案例和修复后复测均直接使用编译后的二进制。证据中的 `audit_subagent_output` 保留该输出。

## 复现

需要 Python 3、Git、可正常使用的 Codex 和当前代码构建的 `specrune`。所有 Go 命令在 `core/` 执行。

```bash
task build
python3 docs/codex-host-acceptance/reproduce.py prepare --binary bin/specrune
```

若未安装 go-task，本轮使用了 Taskfile 中同样的构建参数：

```bash
cd core
CGO_ENABLED=0 go build -trimpath \
  -ldflags "-w -s -X main.version=$(git describe --tags)" \
  -o ../bin/specrune ./cmd/specrune
cd ..
```

将 prepare 输出的目录记为 `ACCEPTANCE_ROOT`。首次 `startup` 可观察未信任状态；之后在同一项目的 Codex `/hooks` 中由用户审阅并信任三个 `specrune codex-hook`。信任流程遵循 [Codex 官方 Hook 文档](https://learn.chatgpt.com/docs/hooks)，不使用跳过信任的参数。

```bash
ACCEPTANCE_ROOT=/tmp/specrune-codex-acceptance-替换为本次输出
python3 docs/codex-host-acceptance/reproduce.py run \
  --root "$ACCEPTANCE_ROOT" --case startup --label before-trust
PATH="$ACCEPTANCE_ROOT/bin:$PATH" codex -C "$ACCEPTANCE_ROOT/project"
# 在 Codex 中输入 /hooks，审阅并信任，再返回终端继续。

python3 docs/codex-host-acceptance/reproduce.py tasks --root "$ACCEPTANCE_ROOT"
for case in startup roles-a roles-b long no-task failure missing; do
  python3 docs/codex-host-acceptance/reproduce.py run \
    --root "$ACCEPTANCE_ROOT" --case "$case"
done
```

脚本会剥离继承的会话身份变量，将 PATH 指向本轮复制的二进制，保留当前模型与认证配置。每次执行保存命令、二进制 hash、版本、事件、最终回答和退出码；同名证据不会被覆盖，可用 `--label` 保存复测。

从 `roles-a.events.jsonl` 的 `thread.started.thread_id` 取父会话 ID，运行 `run --case startup --label resumed-a --resume <ID>` 验证第二轮状态。从 `startup.events.jsonl` 取一个测试父会话 ID，运行 `stale --resume <ID> --root "$ACCEPTANCE_ROOT"` 验证失效指针；该步骤只移动生成的测试任务目录，并在结束或失败时恢复它。

脚本负责执行和留证，**不会把 Codex 退出 0 自动判为验收通过**。应核对实际 developer 消息、子代理读取完整 Hook 文件的命令、报告文件与证据卡。原始宿主会话中可能含全局指令，归档时只摘录对应测试证据。

## 检查与边界

- Codex 聚焦回归测试通过；三角色编译失败、等待超时、成功内容保留、失效任务标识均有断言。两组新增断言先在原实现上失败，再经修复通过。
- 规格引用门禁、全量 Go 测试与 `golangci-lint` 通过。全量测试需要剥离外层 `CODEX_THREAD_ID` 等身份变量；否则现有 `TestDispatchResolvesSessionBoundTask` 的 Claude 夹具会与外层 Codex 身份冲突。本轮保留失败与清理环境后的通过记录。
- `go fix -diff ./...` 仍在 25 个未修改的存量文件上提出现代化建议，退出 1；本次两个 Go 文件没有建议。该检查不记为全绿，存量重构不混入本项。
- 首个已信任 startup 探针错误地只询问“用户 prompt 之前”的 developer 消息，漏报了宿主在用户消息后附加的逐轮提示。真实日志证明提示存在；修正探针范围后重跑通过。这属于验收探针问题。
- 用户在 `/hooks` 看到 `Unnamed`。三个 Hook 的信任记录及实际执行已确认；当前官方配置文档未列出单个 handler 的 `name` 字段，本轮没有将该标签解释为执行失败。
- 本轮未验证 Codex Cloud、其它操作系统或其它 Codex 版本，也未穷举 compact/clear/fork 等启动来源。对应模拟事件测试不能替代这些环境的真实验收。
- 后续两项仍为 Codex 安装预检、dispatch 目标一致性；按用户选择，需本项验收后再开始。
