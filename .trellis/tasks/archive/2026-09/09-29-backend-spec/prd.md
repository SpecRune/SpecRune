# 按仓库代码校准 backend spec

## Goal

`.trellis/spec/backend/*.md` 声称描述「现状」，但审计发现多处陈述与 `core/` 实际代码
不符，且 `internal/ui` / `internal/console` 两个包完全没有规范覆盖。把这些改回
**有 `file:line` 证据的现状描述**，让下一个读者按 spec 动手不会踩空。

## 审计取证（本次已核实）

| 现有 spec 陈述 | 代码实际 | 证据 |
|---|---|---|
| 「用注入式 `log.Logger`」，范本 `ResolveRepoRoot` / `NewFilter(logger)` | 全仓 **0 处** `log.Logger`、0 处 `"log"` import | `rg '"log"' core` 唯一命中是 `trellis/git.go:100` 的 `git log --oneline` 字符串 |
| `ErrUnsafeName`（trellis/paths.go）「继续有效」 | 不存在 | `rg ErrUnsafeName core/internal` 零命中 |
| `errAutostartUnsupported`（platform/autostart_other.go） | 文件不存在，也未标退役 | `Get-ChildItem core/internal/platform` 只有 `browser.go` + `openurl_*.go` |
| `%w` 包装「全仓 80+ 处」 | 48 处 | `rg -c "%w" core/internal` 求和 |
| `internal` 包职责表 | 8 个包，表里只有 7 个，**漏 `internal/ui`** | `Get-ChildItem core/internal` |
| `../frontend/` 两处引用 | 不存在该层 | spec 目录只有 `backend/` + `guides/` |
| `internal/ipc`「JSON-RPC 编解码已删除」 | `ipc/methods.go` 仍持有桥与 console 共用的 JSON DTO | `ipc/methods.go:1-9` 包注释自陈 |
| `internal/platform`「用户级目录定位」 | 包内只剩浏览器启动 + openurl | 同上 |

## Requirements

### R1 修 logging-guidelines.md 的前提错误

「注入式 logger」这一整节描述的是不存在的约定。按实际重写：观测面只有两个——
CLI 的 `App.Stdout` / `App.Stderr`（`core/internal/cli/cli.go`）与 TS 侧
`SPECRUNE_PLUGIN_DEBUG`（`trellis/piplatform/extension.ts`、
`trellis/ocplatform/plugin.ts`）。降级可观测性改用这两个口论证。

### R2 修 error-handling.md 的失效引用

- 哨兵错误表换成代码里真实存在的：`ErrMessageTooLarge`（`ipc/frame.go:24`）、
  `ErrNoBrowser`（`platform/browser.go:11`）、`ErrCanceled`（`ui/prompt.go:24`）；
  包内私有 `errURI`（`mem/filter.go:42`）、`errNoSessionIdentity` /
  `ErrNoTaskRecord`（`trellis/active.go:916,1039`）。
- `ErrUnsafeName`（不存在）、`errAutostartUnsupported`（不存在）移入退役留档段。
- `%w` 计数改 48。

### R3 修 directory-structure.md 的包表

- 补 `internal/ui` 行（职责：唯一样式出口 / TUI 呈现；禁止：业务代码手写 ANSI）。
- `internal/platform` 描述改成实际内容（浏览器启动器 + `openurl` 平台分支）。
- `internal/ipc` 补上 `methods.go` 的 DTO 职责（跨层 JSON 契约唯一定义处）。
- 删掉两处 `../frontend/` 死链。

### R4 新增 `internal/ui` 规范文件

触发 skill 的强制 code-spec 深度条件（渲染契约 + 降级矩阵）。覆盖：
`Env` 降级矩阵（`ui/env.go:8-17,96-105`）、`Printf/Println/Print` 三个出口
（`ui/env.go:110-134`）、huh `MultiSelect` 显式 `Height` 的坑。

### R5 新增 `internal/console` 规范文件

触发条件（API signature + 响应契约）。覆盖 10 个只读 endpoint
（`console/console.go:67-76`）、`readOnly` 405 中间件（`console.go:119-131`）、
`//go:embed all:webroot` 与 `fs.Sub` 层级坑（`console.go:78-84`）、
`pageHTML` 内联回退。

### R6 更新 index.md 清单与硬约束速览

文件清单补 2 个新文件；速览里补「样式必须走 `internal/ui` 出口」一条。

## Constraints

- 只改 `.trellis/spec/backend/`，不动 `core/` 代码、不动 `docs/需求规格.md`。
- 每条陈述要么有 `file:line`，要么明确标注为「已退役留档」。
- 删除死链后不留悬空引用。
- 保留 spec 既有的「~~删除线~~ + 退役注 + 留下的纪律」写法——这是本仓的既有风格，
  不是噪音。

## Acceptance Criteria

- [x] `rg "log.Logger|ErrUnsafeName|autostart|frontend|ResolveRepoRoot|NewFilter" .trellis/spec/backend`
      只在明确标注「上一版写错 / 已退役」的注里命中，正文零命中
- [x] 包表 8 行，与 `Get-ChildItem core/internal -Directory` 一致（补上 `internal/ui`）
- [x] 5 份原文件 + 2 份新文件全部有实际 `file:line` 锚点
- [x] `index.md` 清单列出全部 7 份文件（backend 目录 8 个 md 减去 index 自身）
- [x] `.trellis/spec/` 下无悬空相对链接（两处 `../frontend/` 已删）
- [x] `task lint` 0 issues；`go test ./... -count=1` 全绿（纯文档改动，预期无变化）

## Check 环节的结果

自建 2 份 spec 文件里有 **8 处锚点/事实错误**，由 check 环节查出并修正：

| 位置 | 原文 | 实际 |
|------|------|------|
| `ui-guidelines.md:5` | 色值理由在 `docs/design.md` | **该文件不在本仓**（只在归档任务里） |
| `ui-guidelines.md` §5 | `a.Ui()` | `App` 上只有小写 `ui()`（`cli/cli.go:39`） |
| `ui-guidelines.md` §6 | `TestFeedbackLines` 在 `feedback_test.go` | 在 `color_test.go:83` |
| `console-api.md` §2 | 除 `/`、`/api/status` 外都要 `root` | `/api/subagents`、`/api/events`、`/assets/*` 不读查询参数 |
| `console-api.md` §3 | 越界/400 行号写裸 `:86-90` | 那些行在 `taskdetail.go` 不在 `console.go` |
| `console-api.md` §6 | 8 条契约「已锁住」 | 实际只有 8 个测试；`Allow` 头、`/assets/` 层级、缺参 400、符号链接基准、索引回退**无测试**，已拆成「已锁住」+「尚未覆盖」两张表 |
| `logging-guidelines.md` | 熔断告警是 `console.warn` | 是 `process.stderr.write`（`extension.ts:264-269`） |
| `quality-guidelines.md` | `cases.Lower` 在 `initbootstrap.go:49` | 在 `:54`，论证注释在 47-53 |
| `error-handling.md` §1 | `App.Run` 用 `errors.As` | 用 `errors.AsType`（`cli.go:137,145`） |

**这是本任务最贵的一课，已回灌进
[guides/index.md](../../spec/guides/index.md)（新增「Writing or Updating Specs」清单）**：
新写的 `file:line` 锚点必须重开文件核过——**错锚点比没锚点更糟，它读起来像已验证过**。

## 附带发现（未在本任务修）

`quality-guidelines.md` 的 jscompat 自查命令实跑 30+ 处命中，且**不全是纯展示路径**：
`io.go:134` `Slugify`、`platform.go:45,48` 平台键折叠都直接决定磁盘内容。
本任务只把失真的「应只命中展示路径」这句改成按类分判据 + 逐处锚点，
**没有改代码**。若要进一步收紧（`Slugify` 走 `jscompat`、平台键限 ASCII），
应另开任务——那是行为改动，先改 `docs/需求规格.md`。

## Notes

- 本任务只动 spec，代码零改动，因此不需要 design.md / implement.md。
- 判断依据是「spec 声称描述现状」——凡是能在 `core/` 里查证的，一律以代码为准。
