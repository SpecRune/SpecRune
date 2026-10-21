# 规格体检收尾：B/C 级修正

## Goal

修掉 spec-health 体检 B/C 级里**经复核成立**的条目，并记录复核中推翻的条目及理由。

## 备选方案

### 决策 1：体检报告要不要照单全收？

| 方案 | 代价 |
|---|---|
| 照报告逐条改 | 7 条 B 级里 2 条是误报、2 条只是缺出处。照改会把正确的内容改坏——本轮实际发生了两次（见下） |
| **先复核再改**（选定） | 多一轮 `rg` / 实跑命令，但能拦住误报 |

选第二。判据：**语义体检有误报率**（技能文档自己写明它不是 CI 闸门），而"照着报告改"与"按事实改"在 diff 上长得一样，事后无法区分。

### 决策 2：B2 的两份 `killHookTree` 算不算重复定义？

| 方案 | 问题 |
|---|---|
| 按报告把锚点改到 `hookproc_windows.go:35` | `cli-command-surface.md:226` 讲的是 `Getpgid(0)` 比对——那是 unix 实现。改到 windows 侧反而指错 |
| **判定为平台分支文件的正常形态，不改**（选定） | 两个文件各一处 `func killHookTree`，符合 `directory-structure.md` 的平台分支约定 |

### 决策 3：B3 剩下的 2 处 `sqlite.go:<行号>` 要不要清到零

| 方案 | 代价 |
|---|---|
| 字面清零（`openViaTempCopy` 补进签名表再改指针） | 多一处签名维护点，收益只是让检查项归零 |
| **就停在"签名已单点"**（选定） | B3 的病灶是签名两份，已消除；剩余两条是准确的行号事实（章节范围 + 函数位置），改掉会丢信息或指向不存在的锚点 |

判据：**改动的标准是"实质问题有没有解决"，不是"报告里的字面项有没有归零"。**

### 决策 4：C2/C3/C4 不做

复核后三条都不成立：C2 的 `guides/index.md:145` 是一句路由而非复述；C3 的锚点列表正是 `spec-ref-check` 的校验对象，删掉会削弱检测；C4 的段落是对"没人要求过"这一误判的**反驳**，不是结论复述。

## 本轮由我引入、被 check 抓到的两个缺陷

1. **B4 把一行复制成两行**：根命令表**本来就有** `hook-claude`，我照着体检报告"补"了一行，造成重复。check 合并回一行。
2. **乱码修复的二次错误**：`karpathy-ponytail-thinking-guide.md` 第一次写回时误把第 6 节的 `→` 箭头写成别的字符，第二次重写才恢复。check 用 `git diff` 逐行核过 `→` 与 `O(n²)` 都完好。

教训：**"报告说 X 缺了"不等于"X 真的缺"**——改之前先 `rg` 一次就能拦住第 1 条。

## 验证

- `specs --check` 真错误 0、断言判假 0
- `rg '鈥|\uFFFD'` 在 `.specrune/spec/` 下零命中
- 定向测试绿：`TestDispatchCoversEveryRootCommand` / `TestEveryCommandShortCircuitsHelp` / `TestHelpTokensHaveNoSideEffects` / `TestJSONCheckpointTableMatchesSource` / `TestPlatformInfoJSONFieldNames`
