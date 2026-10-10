# 样式与交互契约（`internal/ui`）

> 覆盖 req:cli-contract#cli-interaction-style 体系在 `core/internal/ui/` 的落地：样式出口、符号表、降级矩阵、
> 反馈行语法、交互表单与 huh 主题。
> 不覆盖：色值的设计理由（`style.go:3-4`、`theme.go:8` 注释引用的
> `design.md` **不在本仓**，只在本任务的历史归档里存在）、依赖选型
> （在 quality-guidelines.md）。

---

## 为什么这份规范是 code-spec {#why-code-spec}

样式层有三类属性是**肉眼可见但测试默认不覆盖**的：降级档位、符号选择、渲染裁剪。
它们坏了不会被编译器和单元测试发现，只会等用户在真机上看见。
2026-09-29 已实际发生一次：多选框显式设高度之前，**全套测试绿，而第二个平台
在真机上根本看不见**（`git 94684a8`）。所以本文件强制带签名、契约、验证矩阵
与测试断言点。

---

## 1. 职责与边界 {#scope-and-boundaries}

- `Env` 是 specrune CLI 的**唯一样式出口**。业务代码不得手写 ANSI 转义；
  所有含样式 token 的输出必须经 `Env` 的打印方法落地——降级剥离发生在出口处，
  直接 `fmt.Print` 到原始流会把 ANSI 漏进管道（`ui/env.go:1-18`）。
- **零 ANSI 的实现取「不渲染」而非「渲染后剥离」**：降级档的 token 方法直接
  返回原文，出口写原始字节，不依赖任何转义序列剥离器的完备性
  （`ui/env.go:16-17`）。
- `ui` **不反向依赖 `cli`**。TTY 判据 `isTerminalFile` 在 `ui/env.go:151-157` 与
  `cli` 侧各存一份，就是为了避开这个环（`ui/env.go:136-138` 注释自陈）。

### 文件分工

| 文件 | 内容 |
|------|------|
| `env.go` | `Env` 结构、探测、`resolve` 降级矩阵、三个打印出口 |
| `style.go` | 语义色值对（6 组）与 `Bold`/`Accent`/`OkText`/`WarnText`/`Danger`/`Muted` |
| `theme.go` | huh 表单主题，色板与 `style.go` 共用常量 |
| `symbol.go` | 符号表（unicode + ASCII 两列） |
| `feedback.go` | 反馈行与进度阵列、状态药丸 |
| `prompt.go` | huh 表单封装：`Checkbox` / `Select` |
| `help.go` | 帮助页视觉叠加 |
| `windows.go` / `other.go` | 平台分支（见下） |

---

## 2. 签名 {#signatures}

```go
// env.go
func NewEnv(out io.Writer, in io.Reader, environ []string) *Env  // 探测入口
func NewEnvWith(out io.Writer, styled, unicodeSymbols, dark bool) *Env // 单测用
func (e *Env) Printf(format string, args ...any)
func (e *Env) Println(args ...any)
func (e *Env) Print(args ...any)

// style.go —— 全部在零 ANSI 档返回原文
func (e *Env) Bold(s string) string
func (e *Env) Accent(s string) string
func (e *Env) OkText(s string) string
func (e *Env) WarnText(s string) string
func (e *Env) Danger(s string) string
func (e *Env) Muted(s string) string

// symbol.go
type Symbol int
const (SymOK, SymErr, SymCurrent, SymRunning, SymPlanning, SymCellDone, SymCellTodo)
func (e *Env) Sym(s Symbol) string

// feedback.go
func (e *Env) OKMark() string
func (e *Env) ErrMark() string
func (e *Env) OK(entity, format string, args ...any)
func (e *Env) OKf(format string, args ...any)
func (e *Env) ERR(format string, args ...any)
func (e *Env) Warn(format string, args ...any)
func (e *Env) Items(done, total int) string
func (e *Env) StatusPill(status string, width int) string

// prompt.go
var ErrCanceled = errors.New("交互已取消")                                  // :24
type CheckItem struct{ Label, Desc string; On bool }
type Option struct{ Label, Value string }
func (e *Env) Checkbox(in *os.File, header string, items []CheckItem) ([]string, error)
func (e *Env) Select(in io.Reader, message string, items []Option, defaultIdx int) int

// help.go
func (e *Env) StyleHelp(text string) string
```

---

## 3. 契约：降级矩阵 {#degradation-matrix}

`ui/env.go:8-17`（表）+ `ui/env.go:96-105`（实现）：

| 条件 | `styled` | `unicode` | 说明 |
|------|:--:|:--:|------|
| stdout 非 TTY | false | false | 零 ANSI + ASCII 符号 |
| `NO_COLOR` 置位 | false | **true** | 层级由**形状**承载，不因去色而塌成一行 |
| `TERM=dumb` | false | false | |
| `CLICOLOR_FORCE=1`/`true` | true | 不变 | 显式要求穿透管道 |
| `SPECRUNE_ASCII=1` | 不变 | false | 手工强制 ASCII，供老 conhost 兜底 |

```go
styled = (tty || force) && !noColor && !dumb
unicodeSymbols = tty && !dumb && env["SPECRUNE_ASCII"] == ""
```

- **`NO_COLOR` 优先级高于 `CLICOLOR_FORCE`**（no-color.org 惯例，与 colorprofile 同序）。
- `NO_COLOR` **不改变符号集**——这是设计选择不是疏漏：色是装饰，形状是信息。
- `--json` 路径**根本不经过本包**（调用侧保证，见 `cli/cli.go:37-38`）。

### 背景探测只做一次

`detectDark` 受进程级 `sync.Once` 保护（`ui/env.go:165-184`）。这是样式层**唯一一处
读用户输入**的动作（OSC 查询 + 读 stdin 响应）——重复执行既费性能，也可能在交互
命令（init 的勾选框、各菜单）起来之前多吞一次按键。探测失败默认深色：错一半只影响
色值明暗，不影响语义绑定。

---

## 4. 验证与错误矩阵（交互路径） {#validation-error-matrix}

| 条件 | 行为 | 证据 |
|------|------|------|
| `Checkbox` 的 `items` 为空 | 返回 `(nil, nil)`，**不进 Bubble Tea** | `prompt.go:44-46` |
| `Checkbox` 的 `in` 非真实终端 | 返回错误「stdin 不是终端，无法弹出勾选框」 | `prompt.go:47-49` |
| huh 返回 `ErrUserAborted` / `ErrTimeout` | 统一映射为 `ErrCanceled` | `prompt.go:143-147` |
| `Select` 的 `in` 非 TTY 或 `items` 为空 | 返回 `-1`，**绝不挂住等输入** | `prompt.go:99-101` |
| `Select` 的 `defaultIdx` 越界 | 归一到 `0` | `prompt.go:120-122` |
| `Sym` 收到表外取值 | 返回空串，不 panic | `symbol.go:35-37` |
| `Items` 的 `total <= 0` | 返回空串 | `feedback.go:55-57` |
| `Items` 的 `done` 越界 | 截断到 `[0, total]` | `feedback.go:58` |
| `StatusPill` 收到未知状态 | 无图标、整行 muted | `feedback.go:93-95` |

**`ErrCanceled` 的文案由调用方决定**（init 是「未写入任何文件」，菜单是「保留现状」）
——`ui` 只提供归一化的错误值，不提供话术。

---

## 5. 正例 / 基例 / 反例 {#examples}

**正例**——反馈行带实体名：

```go
ui.OK("backend-spec", "已创建任务")   // → ✓ 已创建任务: backend-spec（实体 bold）
```

**基例**——实体不在行尾，自由形态：

```go
ui.OKf("%s（原为: %s）", new, old)
```

**反例**——业务包绕过样式层手写 ANSI：

```go
// 错：非 TTY 下这段会把转义序列写进管道
fmt.Fprintf(a.Stdout, "\x1b[32m✓\x1b[0m 完成\n")

// 对
a.ui().OK("", "完成")   // App.ui() 返回绑定 Stdout 的 *ui.Env（cli/cli.go:39-44）
```

---

## 6. 必测项与断言点 {#test-assertions}

| 测试 | 断言点 | 文件 |
|------|--------|------|
| 符号表完整性 | `Symbol` 常量数 == `symbolTable` 行数，两列非空 | `symbol_test.go` |
| 降级矩阵 | 每行条件 → `styled` / `unicode` 布尔 | `env_test.go` |
| 反馈行 | **剥离 ANSI 后**与期望文本逐字节一致 | `color_test.go`（`TestFeedbackLines`） |
| 帮助页叠加 | 剥离 ANSI 后与原文逐字节一致（req:cli-contract#cli-self-discovery-contract 逐字不变） | `help_test.go` |
| 符号/色板 | 走 `NewEnvWith` 显式能力，**不依赖进程环境** | `color_test.go` / `symbol_test.go` |

### 渲染必须单独钉

**组件交给 TUI 库后，行为测试不覆盖布局。** `prompt.go` 把交互组件交给
`charm.land/huh/v2` 后，返回值、按键语义、选项装载全在 huh 内部，测试只能观测它们；
**谁可见、框多高、几行不在任何自动覆盖里**。

- **断言入口**：`prompt_test.go` 的 `drive()` 展开 `tea.BatchMsg` 后，
  `View()` 里**选项文本确实可断言**——不需要引 pty，只有「真终端接管」才需要。
  凡是用户能用眼睛发现的属性（选项是否全露、框是否过高、标题是否缺失），
  就要有一条 `View()` 断言。范本 `TestCheckboxShowsEveryOption`。
- **交出去之前先读库源码，别读文档**（详见下节）。

### 断言渲染输出必须钉死终端 profile

styled 档的降级档位由 lipgloss 在**出口处读进程环境**推导
（`colorprofile.Detect`），而探测输入按平台分叉：Windows 看 `WT_SESSION`、
Linux 看 `TERM`/`COLORTERM`、CI 什么都没有。同一条真彩断言在三处分别落
真彩 / ANSI256 / ANSI16，**本地绿而 CI 红**（2026-09-28 `TestFeedbackLines` 在
release 门禁炸出 `\x1b[91m`）。

- 修法：测试内 `t.Setenv("COLORTERM", "truecolor")`，一行，不是产品改动。
- **不能用 `NO_COLOR` 代替**：colorprofile 处理 `NO_COLOR` 的分支带 `isatty`
  前置条件，非 TTY 出口根本不读它——加了是空操作，**真生效时反而剥掉序列让断言变红**。
- Windows 上 `go test` 过**不构成**证据。跨平台差异用 WSL 复现：
  `wsl -e bash -c "cd core && env -u COLORTERM -u WT_SESSION go test ./... -count=1"`。

### 断言「没有 ANSI」的反向坑

上一条钉的是**开了样式之后渲染成什么样**；反过来「输出里没有 `\x1b`」更危险：
req:backend/ui-guidelines#degradation-matrix 的矩阵给非 TTY 出口 `styled=false`，样式层压根不渲染，于是断言**恒真**。
强推 styled 档的做法与那条守护用例见
[testing-guidelines.md](./testing-guidelines.md)「测试纪律」，
范本 `internal/cli/json_style_test.go`。

---

## 7. 反例对照：huh `MultiSelect` 的高度 {#multiselect-height}

**huh v2.0.3** 的 `MultiSelect` 不显式设 `Height` 时走自动分支
（`field_multiselect.go` 的 `updateViewportSize`）：先按选项数取满高，
**再从 `yoffset` 里减一次标题行——标题被算两遍**。2 个选项的视口只剩 1 行，
真机表现是「第二个平台看不见」，而选项确实都在 `filteredOptions` 里、
按键也确实对，**全套测试绿**。

```go
// 错：交给 huh 自动算 → 标题算两遍 → 视口少一行
return e.newForm(huh.NewMultiSelect[string]().
    Title(header).Options(opts...).Value(chosen))

// 对：+1 是标题那一行
return e.newForm(huh.NewMultiSelect[string]().
    Title(header).Options(opts...).
    Height(len(items) + 1).          // prompt.go:90
    Value(chosen))
```

三条随之而来的纪律：

1. **终端不够高时 huh 会把字段压回视口内并滚动**，那才是想要的行为——
   宁可滚动，不要静默藏选项。所以 `Height` 按「选项数 + 1」给满，不按终端高给。
2. **`Select` 无此问题**（自动分支不减 yoffset）。**别拿单选正常去推断多选正常**。
3. **别把「我以为测不了」写进注释当理由**。修复前的 `TestFormsRenderTitleAndOptions`
   写着「多选选项列表不在断言范围，异步链展不开，硬断言只会得到假失败」——
   这是没试就下的结论。注释里的托辞会让下一个读者以为「这里测过了」，比不写更糟。

---

## 8. 其他约定 {#other-conventions}

- **勾选前缀必须来自符号表**：`theme.go` 用 `SetString(e.Sym(SymOK) + " ")` /
  `e.Sym(SymCellTodo)`，与输出层同一套字形（含 ASCII 回退）。直接用 huh 默认的
  `[•]` 会让表单与输出变成两套视觉语言。
- **不要用 `huh.ThemeCharm`**：它的紫/品红与「一色一义」冲突（`theme.go:10-12`）。
  要改色用 `.Foreground(...)` 就地改，**不要整个替换**——`ThemeBase` 已在部分字段上
  `SetString`（`→ ← [•]` 等），替换会把字形一起丢掉。
- **主题的 `isDark` 用 huh 传进来的值**（表单启动时 Bubble Tea 查的背景），
  不要用 `Env` 自己缓存的探测结果，否则会出现「输出层按深色、表单按浅色」的割裂
  （`theme.go:14-16`）。
- **样式方法返回的串不能直接拿去 `padRight`**：着色后的串混着 ANSI，
  按 rune 数补空格会数错。`StatusPill` 的做法是**先补齐再着色**
  （`feedback.go:74-80`）。
- **`--json` 路径禁止经过本包**（`cli/cli.go:37-38`）。
- 新增符号只在 `symbol.go` 加一行，**两列都必须非空**，完整性由测试锁死
  （`symbol_test.go` 的 `TestSymbolTableCompleteness`）。