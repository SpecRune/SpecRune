# 样式与交互契约（`internal/ui`）

> 覆盖 req:cli-contract#cli-interaction-style 在 `core/internal/ui/` 的落地：样式出口、符号表、
> 降级矩阵、反馈行语法、交互表单与 huh 主题，以及全 CLI 共用的终端判定。
> 不覆盖：色值的设计理由（`style.go` / `theme.go` 注释引用的 `design.md` **不在本仓**）、依赖选型
> （req:guides/quality-guidelines#build-toolchain）。

---

## 为什么这份规范是 code-spec {#why-code-spec}

样式层有三类属性**肉眼可见但测试默认不覆盖**：降级档位、符号选择、渲染裁剪。它们坏了不会被编译器
和单元测试发现，只会等用户在真机上看见——多选框显式设高度之前，**全套测试绿，而第二个平台在真机
上根本看不见**。所以本文件强制带签名、契约、验证矩阵与测试断言点。

---

## 职责与边界 {#scope-and-boundaries}

- `Env` 是 specrune CLI 的**唯一样式出口**。业务代码不得手写 ANSI 转义；所有含样式 token 的输出
  必须经 `Env` 的打印方法落地——降级剥离发生在出口处，直接 `fmt.Print` 到原始流会把 ANSI 漏进管道。
- **零 ANSI 的实现取「不渲染」而非「渲染后剥离」**：降级档的 token 方法直接返回原文，不依赖任何
  转义序列剥离器的完备性。
- `ui` **不反向依赖 `cli`**。终端判定只有一份：`core/internal/ui/env.go` 的 `isTerminalFile`，经
  `IsTerminal` 导出，`cli` 侧的交互判定（`stdinInteractive`）调它。判据是「句柄上能做终端操作」
  （`term.IsTerminal`：Windows 查控制台模式，Unix 查 termios），**不是字符设备位**——空设备
  （`os.DevNull`：Windows 的 `NUL`、Unix 的 dev/null）是字符设备，而 `exec.Cmd` 不设 `Stdin` 时
  子进程拿到的正是它（2026-12-10 实测：detached 的 `update --yes` 因此进了交互表单并挂死）。
  它与 huh / bubbletea 自己的终端判定同源。
- **交互与否只看 stdin，不看 stdout**：13 个交互入口都建立在 `stdinInteractive` 上；纳入 stdout 会让
  `specrune update | tee` 失去交互。样式降级另看各自的输出流（`isTTY`）。
- **终端判定不改文件的 poller 状态**：描述符经 `SyscallConn` 取，不用 `f.Fd()`——后者会让同一个
  `*os.File` 之后的 deadline 失效，而 `hook-serve` 的超时正压在 stdio 的 deadline 上
  （req:core/error-handling#degradation-contract）。

| 文件 | 内容 |
|------|------|
| `env.go` | `Env` 结构、探测、`resolve` 降级矩阵、三个打印出口 |
| `style.go` | 语义色值对（6 组）与 `Bold`/`Accent`/`OkText`/`WarnText`/`Danger`/`Muted` |
| `theme.go` | huh 表单主题，色板与 `style.go` 共用常量 |
| `symbol.go` | 符号表（unicode + ASCII 两列） |
| `feedback.go` | 反馈行与进度阵列、状态药丸、`PadRight` |
| `prompt.go` | huh 表单封装：`Checkbox` / `Select` |
| `help.go` | 帮助页视觉叠加 |
| `windows.go` / `other.go` | 平台分支 |

---

## 签名 {#signatures}

```go
// env.go
func NewEnv(out io.Writer, in io.Reader, environ []string) *Env        // 探测入口
func NewEnvWith(out io.Writer, styled, unicodeSymbols, dark bool) *Env // 单测用
func (e *Env) Printf(format string, args ...any)
func (e *Env) Println(args ...any)
func (e *Env) Print(args ...any)

// style.go —— 全部在零 ANSI 档返回原文
func (e *Env) Bold(s string) string      // : 以及 Accent / OkText / WarnText / Danger / Muted

// symbol.go
type Symbol int                                                          // :9
const (SymOK, SymErr, SymCurrent, SymRunning, SymPlanning, SymCellDone, SymCellTodo) // :11
func (e *Env) Sym(s Symbol) string                                      // :34

// feedback.go
func (e *Env) OKMark() string                                           // :15
func (e *Env) OK(entity, format string, args ...any)                     // :19
func (e *Env) OKf(format string, args ...any)                            // :29
func (e *Env) ERR(format string, args ...any)                            // :35
func (e *Env) Warn(format string, args ...any)                           // :40
func (e *Env) Items(done, total int) string                              // :51
func (e *Env) StatusPill(status string, width int) string                // :71
func PadRight(s string, n int) string                                    // :100

// prompt.go
var ErrCanceled = errors.New("交互已取消")                                 // :24
type CheckItem struct{ Label, Desc string; On bool }                     // :27
type Option struct{ Label, Value string }                                // :34
func (e *Env) Checkbox(in *os.File, header string, items []CheckItem) ([]string, error) // :43
func (e *Env) Select(in io.Reader, message string, items []Option, defaultIdx int) int  // :98

// help.go
func (e *Env) StyleHelp(text string) string
```

---

## 降级矩阵 {#degradation-matrix}

`core/internal/ui/env.go`（降级矩阵表）+ `core/internal/ui/env.go` 的 `resolve`（实现）：

| 条件 | `styled` | `unicode` | 说明 |
|------|:--:|:--:|------|
| stdout 非 TTY | false | false | 零 ANSI + ASCII 符号 |
| `NO_COLOR` 置位 | false | **true** | 层级由**形状**承载，不因去色而塌成一行 |
| `TERM=dumb` | false | false | |
| `CLICOLOR_FORCE=1`/`true` | true | 不变 | 显式要求穿透管道 |
| `SPECRUNE_ASCII=1` | 不变 | false | 手工强制 ASCII，供老 conhost 兜底 |

```go
styled         = (tty || force) && !noColor && !dumb    // env.go
unicodeSymbols = tty && !dumb && env["SPECRUNE_ASCII"] == ""  // :103
```

- **`NO_COLOR` 优先级高于 `CLICOLOR_FORCE`**（no-color.org 惯例）。
- `NO_COLOR` **不改变符号集**——这是设计选择不是疏漏：色是装饰，形状是信息。
- `--json` 路径**根本不经过本包**（调用侧保证，见 `core/internal/cli/cli.go`）。

### 背景探测只做一次

`detectDark` 受进程级 `sync.Once` 保护（`core/internal/ui/env.go` 的 `darkOnce` / `:173`）。这是样式层**唯一一处读用户输入**
的动作（OSC 查询 + 读 stdin 响应）——重复执行既费性能，也可能在交互命令起来之前多吞一次按键。
探测失败默认深色：错一半只影响色值明暗，不影响语义绑定。

---

## 验证与错误矩阵（交互路径） {#validation-error-matrix}

| 条件 | 行为 |
|------|------|
| `Checkbox` 的 `items` 为空 | 返回 `(nil, nil)`，**不进 Bubble Tea** |
| `Checkbox` 的 `in` 非真实终端（管道、文件、空设备 `os.DevNull`） | 返回错误「stdin 不是终端，无法弹出勾选框」 |
| huh 返回 `ErrUserAborted` / `ErrTimeout` | `mapFormErr`（`core/internal/ui/prompt.go`）统一映射为 `ErrCanceled` |
| `Select` 的 `in` 非真实终端（管道、文件、空设备）或 `items` 为空 | 返回 `-1`，**绝不挂住等输入** |
| `Select` 的 `defaultIdx` 越界 | 归一到 `0` |
| `Sym` 收到表外取值 | 返回空串，不 panic |
| `Items` 的 `total <= 0` | 返回空串 |
| `Items` 的 `done` 越界 | 截断到 `[0, total]` |
| `StatusPill` 收到未知状态 | 无图标、整行 muted |

**`ErrCanceled` 的文案由调用方决定**（init 是「未写入任何文件」，菜单是「保留现状」）——`ui` 只提供
归一化的错误值，不提供话术。

---

## 正例 / 基例 / 反例 {#examples}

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
a.ui().OK("", "完成")   // App.ui() 返回绑定 Stdout 的 *ui.Env（cli/cli.go）
```

---

## 必测项与断言点 {#test-assertions}

| 测试 | 断言点 | 文件 |
|------|--------|------|
| 符号表完整性 | `Symbol` 常量数 == `symbolTable` 行数，两列非空 | `symbol_test.go` / `TestSymbolTableCompleteness` |
| 降级矩阵 | 每行条件 → `styled` / `unicode` 布尔 | `env_test.go` |
| 终端判定 | 空设备（`os.DevNull`）、普通文件判非终端；真终端判为终端那一侧走真机手测（req:guides/testing-guidelines#assertion-choice） | `env_test.go` / `TestIsTerminalRejectsCharacterDevices` |
| 终端判定不动 poller | 判定之后 `os.Pipe` 的读 deadline 仍生效；只在 unix 编译，Windows 的匿名管道不支持 deadline | `terminal_unix_test.go` / `TestIsTerminalKeepsDeadlineWorking` |
| 反馈行 | **剥离 ANSI 后**与期望文本逐字节一致 | `color_test.go` 的 `TestFeedbackLines` |
| 帮助页叠加 | 剥离 ANSI 后与原文逐字节一致 | `help_test.go` |
| 符号 / 色板 | 走 `NewEnvWith` 显式能力，**不依赖进程环境** | `color_test.go` / `symbol_test.go` |

终端 profile 锚定、「无 ANSI」负向断言的前提、TUI 渲染盲区与 `drive()` 断言入口，见
req:guides/testing-guidelines#terminal-and-render。

---

## 反例对照：huh `MultiSelect` 的高度 {#multiselect-height}

```go
// 错：交给 huh 自动算 → 标题算两遍 → 视口少一行
return e.newForm(huh.NewMultiSelect[string]().
    Title(header).Options(opts...).Value(chosen))

// 对：+1 是标题那一行（prompt.go）
return e.newForm(huh.NewMultiSelect[string]().
    Title(header).Options(opts...).
    Height(len(items) + 1).
    Value(chosen))
```

三条随之而来的纪律：

1. **终端不够高时 huh 会把字段压回视口内并滚动**，那才是想要的行为——宁可滚动，不要静默藏选项。
   所以 `Height` 按「选项数 + 1」给满，不按终端高给。
2. **`Select` 无此问题**（自动分支不减 yoffset）。**别拿单选正常去推断多选正常**。
3. **别把「我以为测不了」写进注释当理由**。注释里的托辞会让下一个读者以为「这里测过了」，比不写
   更糟。

---

## 其他约定 {#other-conventions}

- **勾选前缀必须来自符号表**：`core/internal/ui/theme.go` 的 `Env.theme` 用 `SetString(e.Sym(SymOK) + " ")` /
  `e.Sym(SymCellTodo)`，与输出层同一套字形（含 ASCII 回退）。用 huh 默认字形会让表单与输出变成
  两套视觉语言。
- **不要用 `huh.ThemeCharm`**：它的紫/品红与「一色一义」冲突（`core/internal/ui/theme.go`）。要改色用
  `.Foreground(...)` 就地改，**不要整个替换**——`ThemeBase` 已在部分字段上 `SetString`，替换会把
  字形一起丢掉。
- **主题的 `isDark` 用 huh 传进来的值**（表单启动时 Bubble Tea 查的背景），不要用 `Env` 自己缓存的
  探测结果，否则会出现「输出层按深色、表单按浅色」的割裂（`core/internal/ui/theme.go`）。
- **样式方法返回的串不能直接拿去补齐**：着色后的串混着 ANSI，按 rune 数补空格会数错。`StatusPill`
  的做法是**先补齐再着色**。宽度补齐统一走 `ui.PadRight`（按 rune 计）。
- **`--json` 路径禁止经过本包**。
- 新增符号只在 `symbol.go` 加一行，**两列都必须非空**，完整性由测试锁死。
