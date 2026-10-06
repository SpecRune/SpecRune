# 死 --json flag 与单向 json 护栏

## Goal

`update --json` 与 `uninstall --json` 声明即死（`lifecycle.go` 两处 parseArgs 声明、文件内
无任何 `boolFlag("json")` 读点）；`task set-branch / set-base-branch / set-scope / set-meta`
的 `--json` 同样声明即死（`taskSetField` 声明后无读点，§15.2:904 自认是同族怪癖）。
根因：`json_style_test.go` 自称覆盖「全部 33 处 `boolFlag(json)`」，但它扫的是**调用点**
而非**声明点**——「用了 json 必须 return」有守护、「声明了 json 必须用」没有，护栏只锁了
一个方向。本任务逐条裁决六处死 flag 并把护栏扩到声明点方向。

## 裁决（本任务的核心决定）

**六处全部删除，不实现。** 逐条理由：

| 声明点 | 裁决 | 理由 |
|---|---|---|
| `update --json`（`lifecycle.go:182`） | 删 | 交互式升级流程，零消费方（CLI 测试、平台代码、文档全查无）；输出是人读反馈行 |
| `uninstall --json`（`lifecycle.go:755`） | 删 | 同上 |
| `task set-branch/set-base-branch/set-scope/set-meta --json`（`taskSetField`，`task.go:1057`） | 删 | 写操作无机器读取场景；§15.2 已把 set-status 定为该族唯一 JSON 契约；§15.2:904 明文这是「解析了却不生效」的怪癖 |

否决「给 set-* 族实现 --json」：没有消费方时发明输出契约是纯维护负担；同族
`set-status` 已有五字段契约（§15.2），真实需求出现时按契约加读点重建（新护栏会
强制这一点）。

**行为影响（实测修正）**：`parseArgs` 的既有契约是**从不拒绝未知 flag**——未声明的
flag 被静默吸收（下一参数不以 `--` 开头则吞为取值，否则当 bool）。因此删除声明
不改「`--json` 被静默忽略」的结果，用户可见差异只在边界形态：`--json` 后紧跟非
flag 参数时该参数被吞、后续参数整体左移——实测（2026-10-06）：`set-branch --json
x master` 的落点是「找不到任务 master」（退出码 1）；参数被吞光时才是缺引用的
用法错误（退出码 2）。对一个从未在帮助与文档里宣传过的 flag，这是可接受的边缘
变化（平台代码与文档均已核实零使用）。不为此改 `parseArgs` 契约：那会波及全部
命令，属独立任务。

## Requirements

1. 删除六处 `--json` 声明（上表三行），`rg` 复核 cli 生产代码零残留死声明。
2. 护栏扩到声明点：新增测试（落 `json_style_test.go`，与既有读点护栏同文件）——
   AST 扫描 cli 生产代码全部 `parseArgs` 调用，声明含 `"json"` 的**外层函数**必须含
   `boolFlag("json")` 或 `flag("json")` 读点；失败信息含 `文件:行号`、函数名与两条
   修复路径（删声明 / 加读点+登记检查点）。
3. 既有注释同步：`json_style_test.go` 头注「33 处」若因本次改动语义漂移则一并修正；
   死声明的删除不改读点数，预期只是措辞复核。
4. 规格同步：
   - `docs/需求规格.md` §15.2:904「（同族 `set-*` 解析了 `--json` 却不生效是已知怪癖，
     本命令按契约真正输出）」——怪癖已清除，按 §N 编号只追加不重排的约定原地
     删除线+追记一句（含日期与「六处声明删除、护栏扩到声明点」的去向）。
   - `.trellis/spec/backend/cli-command-surface.md:277` 行「`update` / `uninstall`
     声明但不读取，故不宣传」——改为已删除的事实表述。
5. 行为验证：`task set-branch <任务> <分支> --json` 结果与删除前一致（`--json` 被静默
   忽略、命令照常成功）；`parseArgs` 不拒绝未知 flag 是既有契约，不在本任务改动范围。

## Acceptance Criteria

- [x] 六处声明删除；`rg '"json"' core/internal/cli/*.go` 逐点复核无死声明
- [x] `task set-branch <任务> <分支> --json` 行为与删除前一致（静默忽略，退出码 0）
- [x] `task set-branch --json ...`（flag 在前）的边界形态已知：吞参数使引用左移，
      落点是「任务不存在」（退出码 1）或缺引用用法错误（退出码 2），已记录在
      prd 行为影响段
- [x] 声明点护栏测试存在且对当前树绿
- [x] 护栏红灯验证：往 `taskSetField` 的 parseArgs 加回 `"json"`（不加读点）→ 护栏
      红在**断言**上，失败信息含修复路径提示；还原后绿
- [x] §15.2 与 cli-command-surface.md 同步，`specs --check` 退出码 0
- [x] `cd core && go test ./... -count=1` 全绿，`golangci-lint run ./...` 0 issues

## 非目标

- 不给任何命令新实现 `--json` 输出。
- 不动 `jsonCheckpoints` 读点表本身（33 处既有断言不重排）。
- 不清理 `help`/`h` 等其他 flag 的声明-读点关系（护栏范围仅 `json`，见 design D2）。
