# 决策记录：10-06-subagent-compile-stable-assertion

- 来源任务：`.trellis/tasks/archive/2026-10/10-06-subagent-compile-stable-assertion`
- 归档日期：2026-10-06
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`backend`（按 implement.jsonl / check.jsonl 里的 `.trellis/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 决策

**D1：直接测 `CompileContext`，不走 CLI 层。**
§4.3-1 契约的落点在编译函数（`context.go:393-394` 的比较逻辑），CLI 层只是搬运。
直接同包调用可复用 `compile_admission_test.go` 的夹具（`compileFor` 一行编译），
且变异验证可以把改坏点精确钉在比较逻辑上。

**D2：用「改被引用规范文件正文」制造变化段。**
变化的真实主源就是规范文件更新（比改清单、改任务产物更常见），且走完整路径：
manifest → 读取 → 拼进 Block → hash 变化 → 比较失败。改清单制造的是「条目集变化」，
不能证明「正文逐字节比较」真的在工作。

**D3：新文件而非并入 admission 测试。**
admission 文件的主题是「可解释性」（W3-W7），本任务是「对外硬约束的自动化闸门」；
主题不同，失败时的检索入口也不同。共享的只有夹具函数（同包直接用）。

## 备选方案

- **经 CLI 子代理派发命令端到端测**（否决）：链路长、断言要解析 prompt 文本，
  而契约本身在编译函数里；端到端留给已有的 bridge_parity 场景。
- **并入 `compile_admission_test.go`**（否决）：见 D3。
- **只断言 Stable 真值分支、省略首次基线**（否决）：没有基线断言，`Stable=false`
  分支坏了（比如恒 false）会与「首次编译」混同，真值分支的证明力打折。
