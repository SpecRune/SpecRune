# 让 spec check 门禁可行动：修陈旧引用并消除假阳性

## Goal

让 `specrune specs --check` 从「恒退出 1、70 条 problem、无从下手」变成
**退出码有意义、真问题能被修**的门禁。

## 已核实的事实（2026-10-06 实测分类）

`specrune specs --check` 当前报 70 条 `path-ref`。按性质分三类：

| 类别 | 数量 | 能否修 |
|---|---|---|
| 引用**已删除**的包/文件 | ~15 | 能——改对或删掉该句 |
| 引用**真实文件但行号陈旧** | 8 | 能——重新 `rg` 取准确行号 |
| **假阳性**：占位模式、Go stdlib、模块名、机器路径 | ~40 | 需改检查器 |

**真陈旧（已逐条核实存在性）**：`core/internal/daemon`、`core/internal/console`、
`core/internal/platform`、`core/internal/cli/platform/dirs.go`、
`core/internal/trellis/decisions` —— **全部已删除**（daemon 与 console 分别在
已归档的 `09-27-daemon-teardown`、`10-01-console-api-52mzd-fork-rust` 中移除）。
另有 `ocplatform/plugin_e2e_test.go`、`piplatform/extension_e2e_test.go`
两个测试文件从未存在。
注意 `.trellis/spec/backend/decisions/` **确实存在**（3 个决策文件），
所以 `decisions/index.md` 那批是**路径形态写错**，不是目录消失。

**假阳性的产生机制**（`core/internal/trellis/speccheck.go:122-139`）：
逐行用 `pathTokensInLine` 抽路径样 token，`resolveSpecRef` 解析不出就报 problem。
于是把**文档示例**也当成断言来校验，下列形态全部被误报：

- 占位模式：`archive/<YYYY-MM>/`、`.trellis/tasks/<MM-DD-slug>/`、
  `feature/<主题>`、`decisions/xx.md`、`mydecisions/xx.md`、`<taskDir>/design.md`
- Go stdlib 与模块名：`os/exec`、`x/sys`
- 机器本地路径：`~/.claude/projects/<...>`、`~/.local/share/opencode`、
  `$XDG_DATA_HOME/opencode`、`~/.grok/sessions/...`、`~/.pi/agent/sessions/...`
- 协议片段：`</workflow-state>`、`session/prompt`、`session/context`、`.jsonl`

## 为什么要处理

本仓自己的纪律写着「一个恒红的测试会训练所有人忽略它」。这道门禁恒红、
且 57% 的红条是它自己的误报——于是它既不能当门禁，也不能当线索。
每次有人改 spec 都得先学会**无视**它的输出。

## Requirements

- **R1**：修掉全部真陈旧引用（~23 条）。删除已不存在文件的引用，或把陈述
  改写为仍然成立的事实；行号锚点重新 `rg` 取当前值。
- **R2**：假阳性按「**分类而非静默隐藏**」处置——检查器继续**报告**它们，
  但把它们标为独立类别（如 `path-example`），且 `spec check` 的退出码**只由真
  错误决定**。
- **R3**：分类规则本身要有测试，且规则必须**窄**——不得因为「token 里含 `<`」
  就一律放过，否则真写错的 `.trellis/spec/<file>.md` 会被当成示例放过。
- **R4**：`specrune spec check` 最终能退出 0（假阳性仍在输出里可见）。

## Acceptance Criteria

- [ ] 真陈旧引用全部处置（逐条列出改动理由，须实测）
- [ ] `specrune specs --check` **退出 0**，且输出仍逐条列出被标为示例的引用
- [ ] 分类规则有测试：真写错的占位路径**仍被报为错误**（反向验证）
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、
      `gofmt -l .` 空、`go vet` 干净
- [ ] 悬空引用总数从 70 降到「真错误 0 + 示例 N」，N 有据可查

## 明确不做

- 不删任何 spec 文件
- 不放宽 `pathLikeToken` 对**普通**路径的判定（R3 说明了理由）
- 不动 `decisions/` 分区的既有豁免（`speccheck.go:109-121`，那段论证成立）
- 不顺手修 spec 里其它陈旧但**未被检查器标记**的内容

## 已定的决策：示例**分类但不报错**

**决定：分两类——示例归入独立类别（如 `path-example`）并继续逐条输出，
但退出码只由真错误决定。**

分类判据（不是「含 `<` 就放过」）：**反引号内、形如路径、含斜杠或扩展名，
但含 `<`／`>` 占位标记，或以 `~/`、`$XDG_` 等机器前缀开头，或属于 Go stdlib
（`os/...`）与模块名**。

- 反例要能自动回到真错误：占位符被替换成真实名字（`archive/2026-10/`、
  `os/exec.go`）后 token 变得可解析或不再命中分类，自动不再被当示例。
- **代价（已知并接受）**：退出码变绿后，「靠 spec check 发现文档里写错的示例路径名」
  这条能力消失。那 40 条里确实可能混有真写错的示例路径，只能靠人读输出。
  选另一条路（静默跳过）会让这条能力消失得更彻底——连输出都没有。
- 因此输出**必须继续列出这些示例**，否则「已分类」就退化成「已隐藏」，
  连审计都做不到。

## Notes

- 假阳性率（40/70 = 57%）本身就说明这不是「几个笔误」，而是分类规则缺失。
- 前置上下文：`10-05-spec-refresh-full-audit`（已归档）做过一次 spec 全面审计，
  但没有处理门禁的假阳性。
- 相关 spec：`quality-guidelines.md`（测试纪律）、`disk-format.md`。
