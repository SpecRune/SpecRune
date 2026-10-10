# 执行计划

- [x] 1. `docs/需求规格.md` 追加 §57（骨架以 skill 为权威；六章节；弃用逐字一致）。
- [x] 2. `disk-format.md` §4 记同一骨架。
- [x] 3. `io.go` `DefaultPRDContent` 改六章节，删 `## Notes`，更新注释。
- [x] 4. native §1.1（`scaffold.go`）列六章节。
- [x] 5. tdd §1.1（`workflowtemplates.go`）列六章节。
- [x] 6. 重建二进制，`specrune workflow --template native --force` 刷新安装副本与哈希。
- [x] 7. 新增 `prdskeleton_test.go`：骨架 / 两份模板 §1.1 / skill 三处一致。
- [x] 8. `go build ./... && go vet ./... && go test ./...` 全绿。

## 验证命令

    cd core && go build ./... && go vet ./... && go test ./...

## 回滚点

- 纯文本改动，`git revert` 即可。
