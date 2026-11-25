# 清理废话注释

## Goal

按 `req:backend/quality-guidelines#comment-doc-conventions` 的判据清掉复述代码的注释与装饰性分节 banner，让代码自己说话；不动任何行为、不动规格树。

## Confirmed Facts

- 判据原文：删掉这行注释，读者会不会做出错误改动；不会就是噪声。
- 本仓注释文化本身很强，绝大多数是「为什么/约束/权衡」，噪声集中在两处：装饰性 banner（`// ====`、`// ----`、`// ──`）与紧贴下一行代码的复述句。
- banner 中有一部分承载真信息（`req:` 引用、判据、理由），只剥装饰、保留文本。
- 起点基线：`gofmt -l .` 无输出、`go vet ./...` 通过、`golangci-lint run ./...` 0 issues、`go test ./...` 全绿、五个插件与 npm/cli 的 `node --test` 全绿。

## Requirements

- 删除纯装饰分节 banner（含包围文件头注释的 `// ====` 上下框）。
- 承载信息的 banner 只剥掉装饰字符，保留为普通注释行；`req:` 引用一条不丢。
- 删除复述下一行代码的注释（如 `// 目录` 之于 `os.MkdirAll`、`// Add 记账。` 之于 `b.Used += size`）。
- 保留解释「为什么」的注释，包括空分支说明、顺序契约、跨平台差异。
- 只改注释，不改任何语句。

## Acceptance Criteria

- [ ] `cd core && gofmt -l .` 无输出，`go vet ./...` 通过
- [ ] `cd core && go test ./...` 全绿（含规格引用闸门 speccheck）
- [ ] `task lint`（`go fix -diff ./...` + `golangci-lint run ./...`）通过
- [ ] `plugins/{dsh,pi,claude,codex,opencode}` 与 `npm/cli` 的 `node --test` 全绿
- [ ] diff 里不含任何非注释改动

## Out of Scope

- 重写注释措辞（只做删除与剥装饰）。
- 改规格树 `.specrune/spec/`。
- 顺手修 `core/internal/cli/task.go` 里遗留的 `_ = filepath.Separator`（另一件事）。

## Open Questions

- 无
