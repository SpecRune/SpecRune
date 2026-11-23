# 门禁补漏：req: 标记必须解析（含无锚点写法）

## Goal

`reqMarkerRe` 只认 `req:<file>#<slug>`，无锚点的 `req:<file>` 既不被校验也不被报告——历史上四处
断址（指向已被搬走的文件）就这样永久静默存活。让无锚点写法按文件存在性校验，失效即报真错误；
同批修正本仓的裸 `req:` 写法与规范文档。

## Confirmed Facts

- 本仓实测 37 处裸 `req:`：36 处指向真实存在的层文件，1 处（`req:backend/`）出现在
  `consistency.md` / `write-time-conflict.md` 的代码写法示例里。
- 裸 `req:` 逃过全部现有判据：它不在反引号里（不触发 path-ref 的 token 检查）、不是 markdown
  链接（不触发 index-ref）、`reqMarkerRe` 要求 `#` 又匹配不上。
- 一次真实受伤：把 `guides/` 的两份文件搬进 `backend/` 时，`ui-guidelines.md` / `ipc-protocol.md`
  等处的裸 `req:backend/<file>` 指向的文件在旧位置上并不存在，门禁全绿。

## Requirements

- `req:<file>`（无 `#`）与 `req:<file>#<slug>` 走同一张候选表；前者退化为文件存在性判定。
- 候选表、`..` 防御、层前缀回退只保留一份实现（`specRefCandidates`），锚点与文件两种查询共用。
- `<` `>` 占位形态（`req:backend/<file>#<slug>`）不校验——它是写法示例，与
  `pathExampleReason` 的「含 <> 占位标记」同口径。
- 失败归入 `anchor-ref`（真错误，退出码非零），文案区分「锚点不存在」与「规范文件不存在」。
- `consistency.md` 的 `anchor-ref` 行写明这条口径。

## Acceptance Criteria

- [x] `req:ghost` 在夹具里报 `[anchor-ref] req: 标记指向的规范文件不存在`（新测试
      `TestBareReqMarkerMustResolve` 六个子用例覆盖存在/不存在/跨层/占位/穿越）。
- [x] 临时移走 `backend/testing-guidelines.md`，`specs --check` 报出 `req:backend/testing-guidelines`
      的两处裸引用（此前全绿）。
- [x] 本仓 `specs --check` 通过；`go test ./internal/specrune/` 1073 通过。
- [x] `consistency.md` 仍在 32768 B 以内（顺带把与裁决段重复的一段并成一句）。
- [x] 补上同源的第二个盲区：门禁只扫 `.specrune/spec/**`，根目录 md、`docs/`、`.github/`
      里的规范路径与 `req:` 从不校验。新测试 `TestSpecCheckGateRepoLevelDocsReferenceLiveSpecFiles`
      扫这三处，实测改坏 `CONTRIBUTING.md` 的路径与 `action.yml` 的 `req:` 前缀都会报红。

## Out of Scope

- Go 注释里的裸 `§N` 收敛（本仓库测试守护，不进产品扫描面）。
- 给下游项目扩扫描面：外围文档的守护只做在本仓库测试里，产品侧 `CheckSpecRefs` 的扫描面
  保持 `.specrune/spec/**`（通用工具不假设下游有哪些外围文件）。
- 给 36 处裸 `req:` 补上锚点：它们语义上是「整个文件」，补锚点要挑块，属于规格重写，留给
  `11-23-spec-cut-slim`。

## Open Questions

- 下游项目若把 `req:<file>` 当散文字面量写在自己的 CLAUDE.md 里，会不会被误报？当前口径是
  「只扫 `.specrune/spec/**/*.md`」，不含其它文件，暂不构成风险。
