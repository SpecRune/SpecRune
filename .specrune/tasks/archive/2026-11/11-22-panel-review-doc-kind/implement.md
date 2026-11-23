# 实施：面板详情补「审查」维度（review.md）

## 步骤

- [x] S1 `plugins/dsh/panel/lib/index.js`：`DOC_FILES` 追加 `["review", "review.md"]`（放在 research 之后）。
- [x] S2 `plugins/dsh/panel/lib/client.js`：`DOC_ORDER` 追加 `"review"`（research 之后），`DOC_LABEL` 追加 `review: "审查"`。
- [x] S3 `plugins/dsh/panel/test/source.test.mjs`：新增断言，钉住 DOC_FILES 含 `review.md`、DOC_LABEL 含「审查」。
- [x] S4 本地验证：读源码确认两处改动；`node --test`（或 `task plugins:test` 中相关用例）通过；确认 review 处于 research 之后。

## 验证命令

- `grep -n "review" plugins/dsh/panel/lib/index.js plugins/dsh/panel/lib/client.js`
- 运行面板 source.test.mjs 断言（或 `task plugins:test`），确认新增断言绿、无回退。

## 备注

- 不改函数体、不改渲染分支、不改 CLI、不改部署机制。
- 若本机存在运行时部署副本，deploy-drift 既存红不计入本任务范围。
