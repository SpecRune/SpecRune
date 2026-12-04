# init --force 不应抹掉 config.yaml 里的用户段

## Goal

`specrune init --force` 重写配置时必须保留用户已有内容，只补缺的键、不抹掉的段。

## Confirmed Facts

- `core/internal/specrune/scaffold.go:936`：`if fileExists(abs) && !p.Force { skip }`——`--force`
  走的是「全覆盖」分支，落到 `:1000` 的 `write(DirWorkflow+"/"+FileConfig, DefaultConfigYAML(), 0o644)`。
- `DefaultConfigYAML()` 是模板原文，不含 `external_tracker` 段，也没有任何项目自定义键。
- 复现（HEAD `582f2a3f` 的 worktree 构建产物上同样成立，属既有缺陷）：
  1. `specrune init --developer Ada --tracker online --tracker-type github --tracker-owner o --tracker-project r`
     → `specrune init --force` → `grep -c '^external_tracker' .specrune/config.yaml` = 0，退出码 0。
  2. `init --force --tracker local` 随后报 `config.yaml 没有 external_tracker 段——先运行 …`，退出码 1。
  3. `session_auto_commit: false` 之类的自定义同样消失。
- `--force` 的正当用途是「模板文件更新/被改坏了要覆盖」，`config.yaml` 是**用户数据**而非模板产物：
  同一批里 `.specrune/workflow.md`、`.specrune/spec/**` 该覆盖，`config.yaml` 不该。

## Requirements

- `init --force` 对 `.specrune/config.yaml` 做**合并**而不是覆盖：模板里有、文件里缺的键补上；
  文件里有、模板里没有的段与键（`external_tracker`、`session_auto_commit`、任何自定义）逐字保留。
- 不做「备份再覆盖」的绕路：用户拿到备份也丢配置，问题没解决。
- 合并失败（文件无法解析）时保留原文件不动、报错指向该文件路径，绝不静默重写成模板。
- 已有测试锁住 `--force` 覆盖 `workflow.md` 的行为不能松：只有 `config.yaml` 特殊。

## Acceptance Criteria

- [x] 已配 `external_tracker` 段的项目跑 `init --force` 后段仍在、`specrune task tracker adopt` 仍能过在线门。
      （端到端验证了「段仍在」；`tracker adopt` 的在线门需要真实平台凭证，未跑——见 review.md 验证证据。）
- [x] 自定义键（`session_auto_commit: false`）在 `init --force` 后保留。
- [x] 缺键补齐：删掉模板自带的 `max_journal_lines:` 行后跑 `init --force` 会被补回。
      （`developer:` 不是 config.yaml 的键——身份存在 `.specrune/.developer` 里，
      原验收拿它当例子是个笔误：模板里根本没有这个顶层键，`DefaultConfigYAML()` 未
      注释的顶层键只有 `session_commit_message` 与 `max_journal_lines`。）
- [x] config.yaml 内容非法（如坏 YAML）时 `init --force` 报错、原文件逐字不变。
- [x] `workflow.md` / `spec/**` 等模板产物的 `--force` 覆盖行为不变（既有测试全绿）。
- [x] 全仓门禁全绿：`cd core && go build ./... && go vet ./... && go test ./...`，
      且 `gofmt -l ./internal` 无输出。（不是 `task pr`——CLI 没有那个子命令。）

## Out of Scope

- `.specrune/` 下其他文件（workflow.md、spec、skills 注入）的覆盖策略。
- 配置迁移框架（版本化迁步）——本次只解决「不丢」。

## Open Questions

（无。`developer:` 那条验收已更正为 `max_journal_lines:`，见 Acceptance Criteria。）
