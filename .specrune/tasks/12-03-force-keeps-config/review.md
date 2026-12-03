# Review 1 — 2026-12-03

Verdict: green

审查方式：两次派 `reviewer` 子代理（`del_mx78ygoa_dzpm`、`del_mx7aavpm_r9ce`）都因超时被 watchdog 杀掉，
产出为空，没有可用的第二双眼睛。本轮由主会话逐行审 diff 并逐条对照 prd 的 6 条验收完成——这削弱了
「fresh eyes」这一点，需要在 finish 时如实记录。

判据：`prd.md` 6 条验收 + `design.md` 4 个决策 + `check.jsonl` 引用的三份规格。

## F1 major — `writeConfig` 是闭包，字节级分支无法单测（已修）
`core/internal/specrune/scaffold.go` 原把四条分支写在 `InitProject` 内联闭包里，闭包只能经由整条
`InitProject` 触发，导致「模板键已齐、无变化」这条分支实际上没有任何断言覆盖。
修法：抽成 `func mergeConfigWrite(repoRoot, rel, template string, perm os.FileMode, force bool, recorder *WriteRecorder, res *InitResult) error`
（`core/internal/specrune/scaffold.go:885`），`InitProject` 里只留一行转调。

## F2 major — 「无变化」分支无测试，且它决定 mtime 与 Updated 记账（已修）
补 `TestInitForceLeavesCompleteConfigAlone`（`core/internal/specrune/init_reinit_test.go`）：
同一次 `init --force` 前后 config.yaml 字节不变、mtime 不变、不进 `res.Updated`、`res.Notes` 里
有指向 config.yaml 的说明、`Recorder.Tracked()` 认领了它。

## F3 major — 合并后的哈希基线没有被断言（已修）
`core/internal/specrune/init_reinit_test.go` 的 `TestInitForceMergesConfigPreservingUserSections`
原先只断言 `Recorder.Tracked()` 里有 config.yaml；认领与基线不是一回事，`InitializeHashes`
（`core/internal/specrune/templatehash.go:328`）才是把磁盘内容写成哈希的那一步。
补断言：`LoadHashes(root)[".specrune/config.yaml"] == ComputeHash(<落盘内容>)`。

## F4 minor — 注释块重复追加没有断言（已修）
`MergeConfigForForce` 的注释回溯只可能搬一次（被搬走的键随即进入 `present`），但没有测试锁住。
`TestMergeConfigForForceAddsMissingTemplateKeys` 补：`# Legacy (upstream reader compat)` 恰好出现 1 次。

## F5 nit — 已接受：合并后 `update` 仍可能重置用户改过的模板键值
基线 = 落盘内容后，下一次 `update` 会把磁盘判成「未改动」，进而拿模板值覆盖用户改过的
`session_commit_message` 之类。这与 `update` 自身的行为一致（`PreserveExistingConfigSections`
只保留模板外的段，模板内的键值本来就以模板为准），且 `core/internal/specrune/templatehash.go`
的 WriteRecorder 注释明确要求「真正写出」与「按当前磁盘合并后无需改动」两种情形都认领。
不改：改了会让「刚被自己写出的文件」立刻在下次 update 里报冲突。

## 复核过的点（无 finding）
- `topLevelKeyRe`（`^[A-Za-z_][A-Za-z0-9_]*\s*:`）只认顶格键名，缩进行、`- item` 序列项、
  引号内的冒号都不命中；注释掉的 `# packages:` 不算模板键。
- 无缺键时 `MergeConfigForForce` 返回磁盘原字节（`return existing`），`merged == string(disk)`
  因此准确等于「无事可做」；CRLF 文件用 `fileEOL(existing)` 追加，行尾不混用。
- 非 force 分支不解析、不报错：用户在编辑中的坏 config.yaml 不该拦住一次普通 `init`（与通用
  `write` 的跳过语义一致）。
- 坏 YAML 分支：`ParseYAMLSubset` 先于任何写入执行，错误信息带绝对路径；原文件不动（端到端已验证）。
- 规格 `.specrune/spec/scope.md` 新增的那句话与实现一致（合并 / 逐字保留 / 坏文件报错不动）。

## 验证证据（本轮实跑）
- `gofmt -l ./internal` 无输出；`go vet ./...` exit 0。
- `go test ./...`（core 全包）全绿：internal/specrune 112.0s、internal/cli 270.5s、
  mem / ipc / tracker / ui / jscompat ok。
- 端到端（`go build -o %TEMP%\sr-test.exe ./cmd/specrune`）：`init --tracker online …` 后
  `init --force` → `grep -c '^external_tracker'` = 1；再次 `--force` → Note 提示未改动、
  仅 `.developer` 被覆写；坏 YAML + `--force --json` → exit 1、原文件逐字不变。
- `specrune task validate 12-03-force-keeps-config` 通过。
