# 「--json」守护把直读 bools 的形态判为错误

## Goal

让 AST 守护能识别「绕过 `boolFlag` 直读 `bools` map」的写法，并把它**判为错误**，
而不是把它当成另一种合法形态纳入扫描。

## 已核实的事实

**`boolFlag` 接受带值形态，直读 `bools` 会漏掉它们。** `cli.go:367-377`：

```go
func (s *argSet) boolFlag(names ...string) bool {
	for _, n := range names {
		if s.bools[n] {
			return true
		}
		if v, ok := s.flags[n]; ok {
			switch strings.ToLower(v) {
			case "true", "yes", "1", "on":
				return true
			}
		}
```

所以 `--json`、`--json=true`、`--json=yes`、`--json=1`、`--json=on` 五种形态
全都会被 `boolFlag` 认出来，而 `flags.bools["json"]` 直读**只认第一种**。
换句话说，直读不是「另一种合法写法」，而是一个**引入 bug 的写法**：
`--json=true` 会被静默忽略，命令退回文本路径，`--json` 的用途正是给
agent / CI 消费。

**现状：生产代码 0 处这样写**，今天没有实际缺陷。`argSet.bools` 是非导出字段，
子包造不出检查点，所以「只扫 `internal/cli` 一层」这个边界成立。

**现有守护认不出它。** `json_style_test.go:615` 的 `isBoolFlagJSON` 只匹配
`<任意>.boolFlag("json")` 调用。下一个人若写成 `flags.bools["json"]`，
守护扫不到、检查点不进表、测试全绿——**且引入一个真 bug**。

## 为什么是「判为错误」而不是「纳入扫描」

若把直读形态纳入扫描并允许它进表，计数就会偏离 spec 记的 33 处，
且等于在 spec 里承认它是一种合法写法——而它不是。让守护**报错**，
既堵住了「引入 bug 却全绿」这条路，又不动 33 这个计数。

## Requirements

- **R1**：AST 守护识别 `*.bools["json"]`（下标为字符串字面量 `"json"`）的索引表达式，
  并报错说明它会漏掉 `--json=true/yes/1/on`，要求改用 `boolFlag("json")`。
- **R2**：报错须带 `file:line`，与既有守护的错误形态一致。
- **R3**：只认**字符串字面量** `"json"` 下标。`flags.bools[name]`（`name` 是变量）
  **不得**误报——`mem.go:152` 的 `parseCountFlag` 就是这种形态，处理的是
  数字选项（`--limit` 等），与 `--json` 无关。误报会让守护变成噪音源，
  而噪音源门禁会被忽略。
- **R4**：反向验证必做——真的写一处 `flags.bools["json"]`，确认守护报错；
  写一处 `flags.bools[name]`，确认**不**报错。

## Acceptance Criteria

- [ ] 写入 `flags.bools["json"]` 时 `TestJSONCheckpointTableMatchesSource` 变红，
      错误信息含 `file:line` 与「改用 `boolFlag`」的指引（须实测）
- [ ] 写入 `flags.bools[name]`（变量下标）时守护**不**报错（须实测）
- [ ] 计数仍为 33 处检查点，spec 的 33 未被改动（须实测）
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、
      `gofmt -l .` 空、`go vet` 干净

## 明确不做

- 不改 `boolFlag` 的实现（带值形态是有意行为，`cli.go:367-377`）
- 不改 `argSet` 字段可见性
- 不把变量下标形态纳入检测（R3 说明了原因）
- 不动 `json_style_test.go` 既有三条测试的断言口径

## Notes

- 前置任务：`10-06-json-bypass-ui-test-lock`（已归档）建立了这个 AST 守护，
  并明确记录了「守护只认 `boolFlag("json")`，直读形态不可见」为遗留缺口。
- 相关 spec：`cli-command-surface.md` §3、`quality-guidelines.md`（测试纪律：
  守护测试不得留可绕过的后门）。
