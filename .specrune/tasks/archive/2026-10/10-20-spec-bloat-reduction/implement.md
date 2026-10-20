# 实施清单：收敛 spec 生成的废话源

## 顺序

按「规则 → 模板 → 运行时 → 同步」推进。规则和模板是纯文本，先落；运行时最后，避免中途半红。

### 1. 规则层（分发侧）

- [ ] `core/internal/trellis/assets/skills/specrune-update-spec/references/code-spec-shape.md`
      — 七节改为「必填四件 + 按需三件」，每件写判据；「Fill every list item」删除，替换为
      「按需节缺失是合法的，写出的必填节不得留空」。
- [ ] `core/internal/trellis/assets/skills/specrune-update-spec/SKILL.md`
      — Out of scope 增补三类（决策过程/未修清单/自述缺勤）及各自落点；与 `code-spec-shape.md`
      的分层口径对齐。
- [ ] `core/internal/trellis/assets/skills/specrune-spec-bootstrap/references/spec-writing.md`
      — 「What does not」增补同一批排除面，避免 bootstrap 与 update 两处规则不一致。

### 2. 模板层

- [ ] `core/internal/trellis/spectemplates.go` — 每个层模板删掉无示例的空节，保留的节至少带一个
      可填的真实示例位；合并「Overview」与「Naming Conventions」这类纯占位节。
- [ ] `core/internal/trellis/spectemplates_test.go` — 若断言了旧节名/旧计数，跟着更新。

### 3. 仓库自用规则

- [ ] `.specrune/spec/backend/index.md` — 收掉 `## 每份 code-spec 的强制形态` 的转述与
      `## 最容易咬人的硬约束（速览）` 的聚合，改为清单 + 指针；约束保留在各自文件的权威块里。
- [ ] `.specrune/spec/backend/disk-format.md` — 「七节」条款改为分层口径。
- [ ] 全仓 `req:backend/index#codespec-shape` / `req:backend/index#hard-constraints` 的引用面
      `rg` 一遍，锚点改名就同步改。

### 4. 运行时

- [ ] `core/internal/trellis/spec.go` — `SpecFile` 加 `BodyLines` / `Headings`，在 `LoadSpecFile`
      里从 `body` 一次算出；新增纯函数算厚度，便于单测。
- [ ] `core/internal/ipc/methods.go` — `SpecEntry` 加 `bodyLines` / `headings`。
- [ ] `core/internal/cli/context.go` — 文本侧追加厚度列与薄文件提示；`--json` 侧填新字段。
      **不得**触碰 `specsCheck` 与退出码。
- [ ] 新增单元测试：厚度口径（围栏、表格、空行、frontmatter）逐类断言。

### 5. 同步与验收

- [ ] `specrune init --force`（或等价）刷新 `.agents/skills/` 安装副本。
- [ ] `cd core && go test ./...`
- [ ] `.\specrune-dev.exe specs --check` 无新增问题。

## 验证命令

```bash
cd core && go test ./... 
cd .. && go run ./core/cmd/specrune specs
```

## 风险文件 / 回滚点

| 文件 | 风险 | 回滚 |
|---|---|---|
| `spec.go` | 改 `LoadSpecFile` 会影响所有读规格的路径 | 新字段纯加法，删掉即回滚 |
| `context.go` | 文本输出格式被测试逐字断言 | 只加列，不动既有列的相对位置 |
| `.specrune/spec/backend/index.md` | 锚点改名会让 `anchor-ref` 变红 | 改名前先 `rg` 全仓引用面 |
| 技能正文 | 安装副本不一致 → `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` 变红 | 重跑分发 |

## 启动前检查

- [ ] design.md 已含 `## 备选方案`
- [ ] implement.jsonl / check.jsonl 各至少一条真实条目
