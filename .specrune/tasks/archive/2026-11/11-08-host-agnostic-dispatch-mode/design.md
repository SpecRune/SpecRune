# 设计：宿主无关的 dispatch.mode

## 架构与边界

- Config 层：`Config.DispatchMode()` 读全局 `dispatch.mode`；`Config.DispatchPhase(phase)` 读按阶段覆盖。
- 路由层：`ResolveBreadcrumbKey` 按 status 推导阶段，选择基础 / inline / mixed 块。
- 宿主判定：`HasSubagentPlatform` 只看目录，不再读 dispatch mode。
- 平台标记：`ResolveEffectivePlatform` 对所有平台在 inline 时返回 `<label>-inline`。
- 迁移层：新增 `specrune workflow sync`，`specrune update` 自动调用。
- 模板层：config 模板、`workflow.md` 注释、两个 mixed 块。

## 配置契约

```yaml
dispatch:
  mode: auto          # auto | inline，全局默认
  research: auto      # auto | inline | subagent
  implement: auto
  check: auto
```

| 取值 | 语义 |
|---|---|
| `mode: auto` | 保持子代理派发 |
| `mode: inline` | 所有阶段内联 |
| phase 缺省或 `auto` | 跟随 `mode` |
| phase 显式 `inline` / `subagent` | 覆盖全局 |
| 全局非法值 | 退化为 `inline`（对齐现有行为） |
| phase 非法值 | 回退到全局 `mode` |

## 面包屑映射

| 阶段 | 条件 | 块 |
|---|---|---|
| planning | research subagent | `planning` |
| planning | research inline | `planning-inline` |
| in_progress | implement subagent + check subagent | `in_progress` |
| in_progress | implement inline + check inline | `in_progress-inline` |
| in_progress | implement inline + check subagent | `in_progress-implement-inline` |
| in_progress | implement subagent + check inline | `in_progress-check-inline` |

`completed` / `canceled` 不涉及派发，保持原块。

## 平台标记

`ResolveEffectivePlatform` 的返回：

| 平台 | subagent | inline |
|---|---|---|
| Codex | `codex-sub-agent` | `codex-inline` |
| Claude Code | `Claude Code` | `Claude Code-inline` |
| 其他 | 原标签 | `<label>-inline` |

只对 inline 加后缀，避免破坏现有 `[Claude Code]` 块的匹配。

## workflow.md 迁移

`specrune workflow sync`：

1. 读 `.specrune/workflow.md`，解析现有 `[workflow-state:NAME]` 块名。
2. 读与当前 `workflow.md` 匹配的内置模板（native / tdd），按顺序取模板块名。
   tdd 只补它自己的块，不注入 native 的 inline 变体。
3. 缺失块追加到文件末尾，带 `<!-- Added by specrune workflow sync -->` 注释。
4. 已存在的块不重复追加；`--check` 只报告，`--dry-run` 打印将追加的内容。

`specrune update` 在模板写入阶段调用同一函数，实现自动迁移。它尊重
`--skip-all` / `--create-new` / `update.skip` 的「不改动现有文件」语义；
`--force` 或模板自动更新会整份覆盖 `workflow.md`，块已经齐全，不再追加。

## 权衡

- 单任务完成四项：共享 `DispatchMode` 与块名契约，拆开会产生接口漂移。
- 不做 `single_agent` 开关：与 `dispatch.mode` 语义重复。
- phase 非法值回退全局：比全局的 inline 退化更安全。
- 只追加缺失块：不改用户已有内容，迁移可逆。

## 回滚

- 单 commit 可 revert。`workflow sync` 只追加块，回滚时删除追加段即可。

## 备选方案

| 方案 | 结论 | 理由 |
|---|---|---|
| A 泛化 `dispatch.mode` + per-phase | 选中 | 复用现有 inline 块，覆盖全部派发点 |
| B 新增 `single_agent: true` | 否决 | 与 `dispatch.mode` 语义重复 |
| C per-phase 只改正文不改面包屑 | 否决 | 模型看不到，配置等于没生效 |
| D 旧 workflow.md 只提示不自动追加 | 否决 | 用户要求自动迁移 |

## 验收映射

- AC1 / AC2 / AC3 → `DispatchMode`
- AC4 / AC5 → `DispatchPhase` + `ResolveBreadcrumbKey`
- AC6 → `ResolveEffectivePlatform`
- AC7 → `workflow sync`
- AC8 → `scaffold.go`
- AC9 → `HasSubagentPlatform`
- AC10 → 测试命令
