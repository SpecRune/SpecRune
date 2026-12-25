# 样式与交互契约（`internal/ui`）

> 具体 API、符号表与实现细节以 `core/internal/ui` 源码和测试为准；本文只保留样式降级、终端判定与交互边界契约。

## 职责与边界 {#scope-and-boundaries}

`Env` 是 CLI 唯一样式出口：业务代码不得手写 ANSI，所有带样式 token 的输出必须经 `Env` 打印方法落地；零 ANSI 档直接返回原文，不做“渲染后剥离”。`ui` 不反向依赖 `cli`，终端判定只有一份且必须判断“句柄能否做终端操作”，不能按字符设备位判断（空设备也是字符设备）。交互与否只看 stdin，输出样式降级另看各自输出流。终端判定不得改变 `*os.File` 的 poller 状态（用 `SyscallConn`，不用 `Fd()`），避免破坏 stdio deadline。交互不做 raw mode/备用屏/终端状态查询，只打印与读行。

验证：go test ./internal/ui ./internal/cli（终端判定与交互边界断言）。

## 降级矩阵 {#degradation-matrix}

样式与 Unicode 符号能力独立降级：stdout 非 TTY 降为无样式+ASCII；`NO_COLOR` 或 dumb 终端关闭颜色；`CLICOLOR_FORCE` 可显式穿透管道；`SPECRUNE_ASCII` 强制 ASCII 符号。`NO_COLOR` 不改变符号集，因为颜色是装饰、形状是信息；`--json` 路径绝不经过样式层。颜色固定为五种语义域的 16 色 SGR，不做 profile 探测或背景明暗探测，空字符串不着色。具体判定见 `core/internal/ui/env.go` 及降级测试。

验证：go test ./internal/ui（`NO_COLOR`/非 TTY 降级矩阵断言）。

## 验证与错误矩阵（交互路径） {#validation-error-matrix}

`Select` 对空项、非真实终端/零值 Prompt、EOF/Ctrl-D 必须返回 -1 且不挂起、不输出提示；默认项越界归零，空行取默认，编号从 1 起并忽略前后空白，非法/越界重问，连续无效放弃。`Sym` 未知值返回空串不 panic；`Items` 对非正总数/越界计数安全；未知状态无图标且弱化显示。`ErrCanceled` 由交互调用方在取消/断流时产生，`ui` 只提供值，文案由调用方决定。

验证：go test ./internal/ui ./internal/cli（错误码与取消值断言）。

## 反例对照：一次问答只能用一只读取器 {#single-reader}

同一 `*os.File` 不能开第二个 buffered reader，否则先开的 reader 会把多行粘贴吞进缓冲区，后续提问永远等不到数据。`Prompt` 必须同时绑定文件与唯一读取器；非 `*os.File` 或零值 Prompt 直接视为不可交互。`File` 决定能否交互，`Lines` 决定如何读；编号解析等纯函数逻辑必须有表驱动测试。

验证：go test ./internal/ui（单一读取器与表驱动解析断言）。

## 测试断言点 {#test-assertions}

测试锁定：符号表完整且两列非空、降级矩阵每行、五语义色互异且不含真彩/256 色、零 ANSI 档不产生转义、空设备/普通文件判非终端、终端判定不破坏 Unix pipe deadline、编号解析与连续无效放弃、非交互路径零输出、反馈行剥离 ANSI 后逐字节一致、帮助页叠加不变。真终端按键/读行等无法单测的路径按手工清单验证。`--json` 输出不得出现 ANSI。

验证：go test ./internal/ui ./internal/cli（样式输出矩阵与 `--json` 字节一致断言）。

## 其他约定 {#other-conventions}

语义色只能落五种既定域，不新增第六种色相；含样式的字符串不能按 rune 补齐，必须先补齐再着色，宽度统一走 `ui.PadRight`（按 rune）。新增符号只改符号表并保持两列完整；`Prompt` 的读取器由 CLI 唯一提供。

验证方式：`验证：go test ./internal/ui ./internal/cli`。
