---
status: VERIFIED
sources:
  - path: core/internal/trellis/platform.go
    lines: 91-176
  - path: core/internal/trellis/active.go
    lines: 375-422
  - path: core/internal/trellis/active.go
    lines: 983-1053
  - path: core/internal/trellis/store.go
    lines: 185-303
  - path: core/internal/trellis/store.go
    lines: 612-762
  - path: core/internal/trellis/task.go
    lines: 183-203
  - path: core/internal/cli/dispatch.go
    lines: 38-56
  - path: core/internal/cli/codex_hook.go
    lines: 87-169
  - path: core/internal/cli/session_routing_test.go
    lines: 33-119
revision: 5f0f505415e647a42049a8be25e8f04fd963f1d9
---

# Codex 严格派发输入：当前源码事实

研究代理只读调查并返回正文，由协调会话落盘；未把阅读当成运行验证。研究底单：../.dispatch/strict-dispatch-inputs.json。

## 身份解析
ResolveSessionFor 在环境身份冲突时返回空 platform/key 与 error，不保留部分识别结果（platform.go:100-111）。成功时显式 --context-key 优先，随后 TRELLIS_CONTEXT_ID，随后原生身份；codex_* key 与唯一 CODEX_THREAD_ID 都识别为 Codex。TRELLIS_CONTEXT_ID=pi_* 压过继承的 CODEX_THREAD_ID。DetectPlatform 本身不根据 CODEX_THREAD_ID 识别 Codex（platform.go:40-111）。当前 dispatch 在显式 --task 时完全跳过该链（cli/dispatch.go:38-56）。把所有显式任务都改为身份强制会改变非 Codex 原行为。

## 路径与 active
ResolveTaskDir 支持精确裸名、唯一后缀、symlink 真实范围检查并拒绝 tasks 根；返回 tasks 词法路径（store.go:185-303）。它允许路径形式的不存在目录返回，须再检查存在性及 task.json。ResolveActiveTask 只读指定会话，stale 不覆盖 task.json 缺失/损坏（active.go:983-1053）。LoadTask 缺文件返回 nil,nil，坏 JSON 报错，缺 status 返回 unknown（task.go:183-203），故不能仅用非空 StatusHint 证明记录有效。真实目录比较可避免不同字符串误判同一任务。

## 启动竞态
Hook 在 SubagentStart 时按事件父 session_id 重新读取 active，环境读取关闭（codex_hook.go:87-118）。派发 A 后父切 B，会交付 B；头中 Role/Active task 可与明确 expected task 比较（:152-169）。这能发现 dispatch 到 Hook 之间的切换，不能证明 Hook 交付后父绑定永久不变；当前无跨时点锁。HEAD 模板仅要求 mismatch 先向父解决，没有严格 expected-task 协议；工作树原含方案一未提交内容，不代表该 revision 已有行为。

## task start 的状态影响
StartTask 检查清单/design，绑定、推进 planning/canceled 为 in_progress、记录 branch/worktree，并调用 after_start（store.go:652-762）。SetActiveTask 内部能力只写指针，create 依它绑定 planning（active.go:825-851；store.go:612-624）。CLI 没有独立 task bind，不能把 start 提示称作纯绑定操作。

## 已有测试
session_routing_test.go:33-119,209-227 有原生 Codex、冲突零写入、显式恢复及 generic override 的测试；本报告仅读，不冒称重跑。先前实现代理后台进程情况无亲历信息。
