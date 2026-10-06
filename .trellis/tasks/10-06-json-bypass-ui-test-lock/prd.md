# --json 绕过 internal/ui 加测试锁

## Goal

给「`--json` 路径永不触碰样式层」这条纪律加测试锁。纪律写进了 spec，
机制只存在于每个 `--json` 分支自己的 `return` 上——全靠作者记得。

## 已核实的事实（2026-10-06 复核，原 PRD 两个数字已修正）

**原 PRD 说「34 个检查点、0 条相关测试」，两个都不准：**

1. **生产检查点是 33 个，不是 34。** 多出来的那 1 处 occurrence 在
   `core/internal/cli/mem_test.go` 里——是**测试文件**，不是检查点。
   `cli-command-surface.md` 的三处记的都是 33，与生产代码一致。
   PRD 自己的 Notes 也提示过「34 这个数字本身可能已变」，确实变了。
2. **不是 0 条测试——但存在的那 1 条是空转的，等价于没有。**
   `core/internal/cli/style_test.go` 原有 `TestJSONPathNeverTouchesStyle`，
   断言 `task create --json` 输出不含 `\x1b`。可它的 `Stdout` 是
   `strings.Builder`（非 TTY）且**没有**设 `CLICOLOR_FORCE`，而 `internal/ui`
   的样式开关是「TTY **或** `CLICOLOR_FORCE` 才开」（`internal/ui/env.go:88-99`），
   于是 `styled=false`、样式层在降级档压根不渲染——`\x1b` 从来就不会出现，
   断言自然恒真。**去掉 `--json` 分支的 `return` 让它继续走样式路径，那条用例照样全绿。**
   它锁的是「输出里没有本来就不会有的东西」。

   所以真实缺口是：**30 处 `--json` 出口检查点，一条都没被真正锁住。**
   （另有 3 处 occurrence 属「读 mode 值」而非出口，见下。）
这仍然是要修的缺陷——「1/33」和「33/33」之间的差距，正是纪律与机制之间的差距。

其余事实：

- `internal/ui` 的硬约束：含样式的输出必须经 `Env` 出口，业务代码不得手写
  ANSI 转义、不得 `fmt.Print` 到原始流——**降级剥离发生在出口处**，
  绕过它就会把转义序列漏进管道。
- 每个检查点都在自己的 `return` 分支里 `printJSON` 或原始 `Fprintln`。
- 后果：`--json` 输出被 ANSI 染色后，下游解析器拿到的是脏数据——而
  `--json` 的用途正是给 agent / CI 消费。

## Requirements

- **R1**：把 `--json` 的测试锁从 1 条扩到覆盖全部 **33** 个检查点。
- **R2**：覆盖须**表驱动列全**同族形态，不是抽一两个代表。漏掉的检查点等于没锁。
- **R3**：断言点是**实际输出字节**（跑命令、看 stdout 里有没有 `\x1b`），
  不是「某分支调用了 printJSON」。
- **R4**：若某检查点当前确实漏了样式出口，本任务修它——测试会先红，
  那正是本任务要暴露的。
- **R5**：不要新增一条与 `TestJSONPathNeverTouchesStyle` 重叠的代表性用例；
  要么把它并入表驱动，要么明确说明两条并存的理由。

## Acceptance Criteria

- [ ] 新测试覆盖全部 **33** 个 `--json` 检查点（与生产代码实测数一致；
      若某检查点无法在测试中构造出实际输出，须逐条列出并说明理由）
- [ ] 断言实际输出无 ANSI，不是断言函数调用
- [ ] 反向验证：临时让某个 `--json` 分支走样式出口，对应用例必红
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、
      `gofmt -l .` 空、`go vet` 干净、`specrune spec check` 不新增悬空引用

## 明确不做

- 不给 `mem` 接 `internal/ui` 样式出口（那是**一致性缺陷**，已归档的
  `cli-help-surface` 任务明确划出范围；本任务只锁 `--json` 不带样式）
- 不改 `internal/ui` 的实现
- 不减少检查点数量
- 不引入不跑命令的「静态检查式」断言（那锁不住纪律，只能锁住当前这一版代码的形状）

## Notes

- 本条在 `.trellis/spec/backend/index.md` 的疑似缺陷表里写着「33 个检查点」
  与「无任何测试锁」，**后者需随本次修复改成实际数字**（1 → 33），
  否则下一个读者会以为一条测试都没有。
- 相关 spec：`cli-command-surface.md` §3、`ui-guidelines.md`（`Env` 出口契约）。
