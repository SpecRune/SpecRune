# 清单与模板集合的差集

清单记录“哪些文件归本工具管”，模板集合记录“当前版本还分发哪些”。两边覆盖面必须双向检查，对不上的部分必须被报告而不是静默隐形。

## 差集：清单有、模板集没有 {#manifest-diff}

`AnalyzeChanges` 的分类循环只遍历模板集合的 key，因此“清单有、模板集没有”的路径必须进入独立的 `NoLongerDistributed` 桶并被报告；模板集有、清单没有则由哈希修复路径处理。模板集合只能由 `specrune.UpdateTemplateSet(cwd)` 一处组装，守护测试和 `cmdUpdate` 必须读同一个函数，不能在别处重拼。

验证：go test ./internal/specrune（`TestAnalyzeChangesReportsUndistributedPaths`）。

## 三条排除项：缺一条，报告就变成噪声 {#manifest-diff-exclusions}

差集不等于孤儿，必须排除：`update.skip` 覆盖的路径；尚未执行迁移的 `From`；受保护或刻意不进清单的路径。**待执行迁移的 `To` 绝不排除**：那是迁移完成后受管文件的当前落位，不在模板集中说明确实已停分发。待执行迁移根与剪枝保留规则必须读同一个来源，否则剪枝保留的键会在同一次运行被差集报成孤儿，反之亦然。

验证：go test ./internal/specrune（排除项与迁移根断言）。

## 只报告，不自动清理 {#manifest-diff-report-only}

差集只报告，不直接写盘、不删除文件或清单条目，也不作为“已是最新”的提前返回条件。清单是所有权记录，自动删条目会撤销 `uninstall` 的 unlink 授权，自动删文件可能删用户数据，两者都不可逆；处置留给人工或具备内容哈希白名单的 `safe-file-delete`。

`update` 的实际顺序是先剪枝（可能落盘）再分析，剪枝结果喂给分析，因此报告实际只可能包含 `.specrune/` 下的键；其余键由剪枝自己的逐条列表告知（不能只报数量）。不要为了“报告更全”调整这个先后顺序，那会牵动 `uninstall` 安全边界。详见 req:core/storage-guidelines#manifest-prune-migration。

验证：go test ./internal/specrune（只报告不清理与先后顺序断言）。

## 报告文案必须说清「谁不再分发」 {#manifest-diff-wording}

报告用独立符号并明确说“清单登记为受管、当前版本不再分发”，不得写成“被你删除”，不得使用删除或未变化符号，必须说明磁盘副本与清单条目不因本次更新改变；不得断言工具曾写入/分发过这些路径，因为清单可能来自无差别扫描。见 req:core/storage-guidelines#manifest-ownership。

验证：go test ./internal/cli ./internal/specrune（报告文案断言）。

## 守护测试：差集必须为空 {#manifest-diff-guard}

真实清单与真实 `UpdateTemplateSet` 的双向差集必须为空或落在明确白名单；合成夹具只能证明夹具干净，不能代替真实清单检查。实现见 `core/internal/specrune/manifestprune.go`、`updater.go` 及相关测试。

验证：go test ./internal/specrune（`TestAnalyzeChangesReportsUndistributedPaths` 与 manifest 守卫）。

## 不做 {#manifest-diff-not-done}

不改 `update` 三向合并语义，不自动清理差集条目，不批量处置差异条目，不恢复已移除的 workflow agents 资产。

验证方式：`验证：go test ./internal/specrune ./internal/cli`（manifest 守卫与报告测试）。
