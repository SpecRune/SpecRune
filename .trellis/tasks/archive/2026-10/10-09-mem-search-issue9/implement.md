# Implement · mem search issue#9

## 执行顺序（每步可独立验证）

1. [ ] **规格先行**（R6）：改 `docs/需求规格.md`——§6.1-9 的「关键词命中密度」措辞，
   并在 §48 后追加 **§49**（`mem search` 评分与作用域契约：轮级计数 / 广度优先密度破平 /
   darwin·windows cwd 大小写归一 / `--cwd all` 保留字）。同步
   `docs/功能对比-与上游Trellis.md` 描述旧公式的行。
2. [ ] **Bug 1 计数**：`search.go` 的 `SearchInDialogueOpts` 命中计数改轮级
   （删 `turnHits`，`UserCount++`/`AsstCount++`），`Count = UserCount + AsstCount` 不变。
3. [ ] **Bug 1 评分**：`search.go` 的 `relevanceScore` 改为广度 `3*u+a`，新增
   `relevanceDensity`；`sessions.go` 的 `SearchMemSessions` 排序改三级
   （Score → density → Recency）。
4. [ ] **Bug 2**：`filter.go` 加 `caseInsensitiveFS()` 并在 `sameProject` 比较前归一。
5. [ ] **Bug 3**：`cli/mem.go` 的 `memBuildFilter` 识别 `--cwd all`；`memPrintHelp` 补提示。
6. [ ] **测试**：
   - 新增注入 vs 讨论回归（断言讨论会话排首位、`Hit.UserCount` 为轮级）。
   - 单轮内重复关键词只计 1（轮级计数直证）。
   - 广度优先 + 密度破平（`relevanceScore`/`relevanceDensity` 直测）。
   - `sameProject` 大小写：darwin/windows 断言异形态命中；linux 保持敏感
     （用卷探测自证前提，遵守 testing-guidelines 跳过纪律）。
   - `memBuildFilter` 的 `--cwd all` → `Cwd == ""`。
   - 复核既有断言：`helpers_test.go` 的 `TestRelevanceScore` 需重写为广度/密度两式；
     `api_test.go:848`（2/1/1）与 `helpers_test.go:261,273` 在单次出现语料下结果不变。
7. [ ] **全量验证**（见下）。
8. [ ] **提交**（代码 + 规格同 commit），`specrune task finish` → 补 spec 更新 → archive。

## 验证命令（除注明外均在 `core/` 下）

```
go test ./...                        # 全量
go test ./internal/mem/... ./internal/cli/...   # 聚焦
go build ./...
go vet ./...
specrune specs --check               # 仓库根；校验 §引用与反引号路径
```

## 风险文件 / 回滚点

- `core/internal/mem/search.go`：计数与评分同处一函数，改错会同时污染摘录逻辑
  （摘录依赖 `tokenFreq`/`positions`，务必保留）。回滚点：变更前 HEAD。
- `core/internal/mem/sessions.go`：三级排序改动，注意保持 `sort.SliceStable`
  （稳定排序是既有契约）。
- 既有断言 `helpers_test.go` 的 `TestRelevanceScore`：语义变更后必须重写，
  否则红——这是预期信号，不是回归。

## Pre-start 检查

- [ ] `prd.md` 有可勾选验收标准；`design.md`（含备选）与 `implement.md` 就位。
- [ ] `implement.jsonl` / `check.jsonl` 各有真实规范条目。
- [ ] 规格章节号取本分支最高 §48 之后 = §49（worktree 基于 master）。
