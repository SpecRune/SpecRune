# implement.md · CLI 交互样式体系

> 顺序执行；每步以可验证命令收尾。所有 go 命令在 `core/` 下执行。
> 状态（2026-09-27）：第一步与第二步均已落地，`go vet ./...` 与 `go test ./...` 全绿。

## 第一步 · 视觉层（先行交付）

- [x] 1. `go get charm.land/lipgloss/v2` → go.mod 仅新增 1 个直接依赖（v2.0.6）；**偏离**：indirect +约 18（实测，§10.3 已同步）
- [x] 2. `internal/ui` 包：env.go（降级判定 resolve + 样式出口）、style.go（六语义 token）、symbol.go（unicode/ASCII 回退表）
- [x] 3. feedback.go：OK/OKf/ERR/Warn + Items 阵列 + StatusPill；**偏离**：删除 `Progress`（20% 刻度）——真实数据无百分比源，`Items` 更精确（见 design.md §4）
- [x] 4. ui 包单测：降级矩阵 9 例、语义域→SGR 精确映射、回退表完整性、Items 边界、帮助叠加零漂移
- [x] 5. 根帮助重排（cli.go）：rootHelpText 常量 + StyleHelp 叠加，文本逐字不变
- [x] 6. task 组样式化（task.go）：列表状态药丸/优先级/阵列；show 字段 muted；各反馈行换 ui helpers
- [x] 7. daemon status / init 完成反馈换 ui helpers（daemon.go、lifecycle.go、misc.go）
- [x] 8. help_test.go 增加 stripANSI 比对口径；style_test.go 非 TTY / NO_COLOR / --json / TERM=dumb 回归
- [x] 9. 验证：`go vet` + `go test` 全绿；二进制三态实测（管道 ESC=0、CLICOLOR_FORCE 有样式、NO_COLOR ESC=0）

## 第二步 · 组件层

- [x] 10. ui/picker.go：`Checkbox` 迁自 pickPlatforms（键位与重绘逐字保留，呈现接入色板；含空选项表短路）
- [x] 11. ui/select.go：`Select` + `ParseChoice` 迁自 chooseOption（逐行读保留；非交互返回 -1；含空选项表短路）
- [x] 12. 调用点替换：pickPlatforms 薄包装（misc.go）、chooseOption 薄包装（prompt.go）、`optionItem` 全量替换为 `ui.Option`（misc/prompt/workflow）
- [~] 13. 手工终端验证：**未完成/待你确认**——仓库惯例不单测交互路径（init_test.go 顶部约定），本会话无法驱动真实终端按键。非交互侧已验：裸调用 init 走显式报错、不尝试 raw 模式
- [x] 14. 终验：`go vet ./... && go test ./...` 全绿；管道下 init/task create/list 与 `--json` 均零 ANSI

## 第三步 · 交互组件改用 huh（2026-09-27 修订）

背景：第一步的第二步自研 prompt（raw 重绘勾选框 + 逐行读单选）经用户实测反馈「手感不佳」，
改用 Bubble Tea 生态的 `charm.land/huh/v2`。

- [x] 15. 规格先行：§20.2 交互组件条款改写（不自研输入循环；短路必须在构造表单之前）、
  §20.3 非目标（去掉「不引入 Bubble Tea」，改为「不进入备用屏」）、§10.3 新增 huh 行
- [x] 16. `ui/theme.go`：用本仓色板构造 huh 主题（`ThemeFunc`），不用 `ThemeCharm` 默认
- [x] 17. `ui/prompt.go`：`Checkbox` / `Select` 改用 `MultiSelect` / `Select`；
  `selectForm` / `checkboxForm` / `newForm` 抽成可测接缝；删除 `picker.go` / `select.go`（含 `ParseChoice`）
- [x] 18. `misc.go`：`pickPlatforms` 保留「非终端显式报错」语义；标题去掉手写按键提示
  （huh 自己渲染帮助行，手写会与真实键位漂移）
- [x] 19. 测试：**交互行为现在可自动验证**——`drive` 驱动表单模型（Init/Update/命令回馈，
  含 `tea.BatchMsg` 展开）：回车取默认项、方向键移动选择、空格切换 + 回车确认、
  非终端短路、主题落本仓色板、勾选前缀取符号表
- [x] 20. 验证：`gofmt` / `go vet` / `go test` 全绿；管道下 init 仍显式报错且零 ANSI，
  `--json` 未被污染（bubbletea 从未接管）

### 已知边界（不假装已覆盖）

- 多选选项列表的**首帧渲染**不在自动测试内：选项装载走 huh 的异步链
  （`updateFieldMsg` → `updateOptionsMsg`），由 `tea.Sequence` 驱动，而 `sequenceMsg` 未导出，
  手写事件循环展不开。真实程序首帧内会跑完该链；观感留给人工跑 init 时看一眼。
- 终端接管本身（raw 模式、真实按键字节流）仍需人工确认。

## 验证命令

```
cd core
go vet ./...
go test ./...
go build -o bin/specrune.exe ./cmd/specrune
.\bin\specrune.exe --help
.\bin\specrune.exe task list
.\bin\specrune.exe task list | Out-String        # 零 ANSI 断言
$env:NO_COLOR=1; .\bin\specrune.exe task list
```

## 风险文件与回滚点

- 高风险：`help_test.go`（§14 契约锁死——剥离 ANSI 口径是唯一允许的测试口径变更）
- 高风险：`misc.go` 原地重绘迁移（已迁入 ui/picker.go，按键解析逐字保留；但交互路径无自动测试覆盖）
- 回滚：视觉层与组件层各为一个提交，可独立 revert

## 开工前检查

- [x] 规格已落档：§20 + §10.3 依赖行
- [x] direction-approved.md 存在且含用户选择原话
- [x] manifests 各 3 条规范/研究条目（implement.jsonl / check.jsonl）

## 检查期发现与处置（2026-09-27，主会话自查）

| 发现 | 处置 |
|---|---|
| `ui.Progress` 死代码（无数据源） | 删除 + 同步 §20.2 / design.md / prd 验收口径 |
| init 末尾 3 行裸 `fmt.Fprintln` 绕过 ui 出口 | 改走 `u.Println` |
| indirect 依赖 +18 远超预估 | 已记入 §10.3 并对用户报告 |
| `x/term` 直接依赖被 go.mod 误列 indirect | tidy 扶正；§10.3 计数改为 6 |
| design.md 原稿给 SingleSelect 写「raw 模式 + ↑↓」 | 实现期删去（违背「按键约定不变」），design.md 已修 |

## 检查期发现与处置（2026-09-27，specrune-check 复查）

| 发现 | 处置 |
|---|---|
| `repo register/unregister` 仍裸写 `✓`（违反 AC3 统一语法） | 改走 `ui.OK`，输出文本不变 |
| prd R2 残留「1 ■ = 20%」口径 | 改为「子任务 1 ■ = 1 项；任务级由子任务派生」 |
| `daemon install-autostart` 反馈把原文括号改成 `: ` | 改用 `OKf` 保留原括号（统一的是符号与色彩，不动标点） |
| §20.2 写全角「错误：」而实现是半角 | 规格改为半角，与既有文案一致 |
| 背景色探测读 stdin 可能吞按键 | 改为进程级 `sync.Once`（至多探测一次），列入人工验证项 |
| 范围蔓延审计 | 未发现未经要求的重构、抽象或顺手改进 |
