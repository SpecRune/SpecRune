---
status: VERIFIED
sources:
  - path: plugins/dsh/panel/lib/index.js
    lines: 219-226
  - path: plugins/dsh/panel/lib/index.js
    lines: 272-298
  - path: plugins/dsh/panel/lib/index.js
    lines: 299-314
  - path: plugins/dsh/panel/lib/index.js
    lines: 1490-1492
  - path: plugins/dsh/panel/lib/client.js
    lines: 1155-1157
  - path: plugins/dsh/panel/lib/client.js
    lines: 1278-1280
  - path: core/internal/specrune/doctor.go
    lines: 108-121
  - path: .specrune/spec/backend/disk-format.md
    lines: 24-32
  - path: .specrune/spec/subagents.md
    lines: 303-305
revision: 691e12d2
---

# DSH 面板调研文件读取面调研

## 问题

很多 SpecRune 调研文件在 DSH 面板任务详情里看不到。表面看像文件名问题，实际需要区分「文件名」与「文件落点」两个变量。

## 面板当前读取规则（源码事实）

`plugins/dsh/panel/lib/index.js:219-226` 的 `DOC_FILES` 只登记六类任务根固定文件名：

- `prd.md` / `design.md` / `implement.md` / `record.md` / `research.md` / `review.md`

`plugins/dsh/panel/lib/index.js:272-298` 的 `readResearchFiles(dir)` 只做三件事：

1. `readdirSync(join(dir, "research"))`；
2. 跳过非 `.md` 条目、子目录、不可读文件；
3. 每个文件读取最多 1 MiB，按 mtime 从晚到早返回。

`plugins/dsh/panel/lib/index.js:299-314` 的 `readTaskDocs(dir)` 只按 `DOC_FILES` 逐个试读，因此任务根只有精确的 `research.md` 会进 `docs.research`。

前端 `plugins/dsh/panel/lib/client.js:1155-1157`：

```js
const researchFiles = t.researchFiles || [];
const docKeys = DOC_ORDER.filter((k) => docs[k] || (k === "research" && researchFiles.length > 0));
```

前端 `plugins/dsh/panel/lib/client.js:1278-1280`：

```js
const researchItems = researchFiles.length > 0
  ? researchFiles
  : (docs.research ? [{ name: "research.md", ... }] : []);
```

因此：

| 任务内文件形态 | 是否显示 | 依据 |
|---|---|---|
| 任务根 `research.md` | 显示（单文件） | `DOC_FILES` + `docs.research` |
| 任务根 `research-<slug>.md` | 不显示 | 不在 `DOC_FILES`，也不在 `research/` |
| 任务 `research/<slug>.md` | 显示（文件列表） | `readResearchFiles` |
| 任务 `research/` 子目录里的 `.md` | 不显示 | `readResearchFiles` 不递归 |
| 任务 `research/` 下非 `.md` | 不显示 | `.md` 过滤 |
| 同时有 `research.md` 和 `research/<slug>.md` | 只显示 `research/` 列表 | 前端优先 `researchFiles` |
| `.specrune/workspace/<dev>/research-*.md` | 不显示 | 不在任务目录，面板不扫 |
| `docs/` 等其他目录的调研 | 不显示 | 不在任务目录，面板不扫 |

## 规范现状

- `disk-format.md:32` 的目录布局把调研产物定义为 `.specrune/tasks/<MM-DD-slug>/research/*.md`。
- `subagents.md:303-305` 明确：research 的仓库可见面是任务 `research/` 下的平铺报告 `.md`，每个主题一个 `<slug>.md`，不建子目录。
- 因此「规范落点」与「面板读取面」在主形态上一致；不一致的是历史旧命名与任务目录外文件。

## 本机存量观察（2026-11-22）

扫描 DSH 工作区中已注册的 SpecRune 项目后，按当前面板规则不可见的调研文件包括：

- `Agents-Anywhere` 的 `10-25-ios-duo-dual-screen`：任务根 `research-duo-api.md`、`research-duo-report.md`；
- `wallpaper` 的 `09-06-search-improvements`：任务根 `research-tinycast.md`；
- `tauri-revive` 的 `09-29-claude-code`：任务根 `research-claude-code.md`；
- 本仓库 `.specrune/workspace/52mzd/research-review-doc-display.md`：不在任何任务目录。

这些样本的共同点是「文件存在且内容完整，但不在面板的两个读取入口内」；文件名本身只要以 `.md` 结尾、放进 `research/` 目录，就不影响可见性。

## 结论

- 面板可见性的决定因素是**落点 + 扩展名**，不是文件名前缀。
- 当前唯一能覆盖多报告的规范形态是 `<task>/research/<slug>.md`；任务根 `research.md` 只能覆盖单报告。
- 任务根 `research-<slug>.md`、`research/` 子目录、`.specrune/workspace/`、`docs/` 都是当前面板读不到的形态。
- `research.md` 与 `research/` 并存时，现有前端只展示 `research/` 列表，根 `research.md` 被遮蔽。
