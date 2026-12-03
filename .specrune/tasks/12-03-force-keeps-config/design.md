# 设计：init --force 对 config.yaml 做合并

## 决策一：磁盘优先，追加模板缺键（与 update 的方向相反）

- `update` 的既有合并是**模板优先**：`PreserveExistingConfigSections`（`core/internal/specrune/updater.go:1154`）
  先拿出厂模板，再把「模板里没有的顶层段」（`ExtractUserConfigBlocks`）追加到末尾。
  理由是 update 的产物是「新版本模板 + 用户私有段」，那是我们希望的默认形态。
- `init --force` 的产物不是「新模板」，而是「用户的配置文件，缺的键补上」。因此方向相反：
  **磁盘内容逐字保留，只把模板里有而文件里缺的顶层键追加到末尾**。
- 为什么不复用 `PreserveExistingConfigSections`：它(a)不补缺键，(b)从不校验/从不失败
  （纯行扫描）。本任务的两条验收（补缺键、坏文件报错不动）它一条都不满足。
- 代价：两条路径的产物形状不同（update 之后模板键在前，init --force 之后在末尾），但键值集合
  与用户内容一致，语义无差。统一两条路径会改变 update 的哈希基线行为，超出本任务范围。

## 决策二：缺键补齐的单位是「键 + 紧邻其上的注释」

- 缺的键追加为独立小块：`key: value` 一行，加上模板中紧贴其上的连续注释行（遇到空行停）。
- 只认**未注释的**模板行（`topLevelKeyRe` 只匹配顶格 `key:`，`# packages:` 不算模板键）——
  与 `ExtractUserConfigBlocks` 的口径一致：模板里注释掉的示例是「用户可选启用」，不能被强行
  写进用户文件。
- 好处：追加出来的是自解释的一小块（`# Legacy (upstream reader compat): ...` + `max_journal_lines: 2000`），
  不需要把整段 8 行的横幅也搬进去。

## 决策三：只在 `--force` 且文件已存在时合并；解析失败即失败

- 文件不存在 → 写模板（与今天一致）。
- 不带 `--force` → 保持今天的跳过语义，**不解析、不报错**（用户没让我们动它）。
- 带 `--force` → 先 `ParseYAMLSubset` 校验磁盘内容；失败则返回指向该文件路径的错误，
  **一个字节都不写**。校验器与 `LoadConfig` 同一套（`core/internal/specrune/yaml.go`），
  所以「能通过 init --force 的文件」必然也能被 `LoadConfig` 读出来，不存在两套口径。

## 决策四：内容无变化时不重写

- 合并结果与磁盘逐字节相同 → 记 `Skipped` + `recorder.Record`，不调 `WriteFileAtomic`
  （不碰 mtime，也不制造无意义的 diff）。
- 有变化 → `WriteFileAtomic`（`core/internal/specrune/io.go`），记 `Updated`。
- 两种情况都必须 `recorder.Record(DirWorkflow+"/"+FileConfig)`：否则 `InitializeHashes` 的
  Merge 分支会保留旧哈希，后续 `update` 把用户的 config.yaml 判成「模板升级」覆盖掉——
  这正是 `core/internal/specrune/templatehash.go` 里 `WriteRecorder` 注释警告的那类缺陷。

## 备选方案

| 方案 | 为什么没选 |
|---|---|
| 备份原文件再整份覆盖（`config.yaml.bak-*`） | prd 已否决：用户手上多一份备份，配置照样丢了，问题没解决 |
| 直接复用 `PreserveExistingConfigSections`（模板优先 + 追加用户段） | 它不补缺键，也从不校验（纯行扫描），两条验收一条都不满足；改了它就等于改 update 路径 |
| 结构化合并：`ParseYAMLSubset` → 深合并 → 重新序列化 | 要求模板里那两个键带注释、顺序、空行，重写会把整个文件变成「机器生成的样子」——正好是用户最不愿意看到的结果 |
| 坏 YAML 时跳过合并、只告警 | 违背「不静默重写成模板」里的另一半：降级成今天的行为等于把缺陷留给下一轮 |
| 把合并写入口做成全局写模式（所有文件都合并） | `workflow.md` / `spec/**` 的 `--force` 语义明确定是「整份覆盖」，只有 config.yaml 是用户数据 |

## 落点

| 位置 | 改动 |
|---|---|
| `core/internal/specrune/updater.go` | 新增 `MergeConfigForForce(cwd, template string) (string, error)`，紧邻 `PreserveExistingConfigSections` |
| `core/internal/specrune/scaffold.go` | `InitProject` 里 `FileConfig` 从通用 `write` 拆出来，走 `writeConfig`（合并 + 跳过/覆写分账） |
| `core/internal/specrune/lifecycle_test.go` | 单测：用户段保留 / 缺键补齐 / 坏 YAML 报错 / 无变化不重写 |
| `core/internal/specrune/init_reinit_test.go` | 端到端：`InitProject(Force:true)` 后 `external_tracker` 段仍在、`LoadConfig` 读得出 |
| `.specrune/spec/scope.md` | init 语义段落补一句「`--force` 对 `config.yaml` 是合并非覆盖」 |

## 不做

- 不改 `PreserveExistingConfigSections` 的行为（update 路径不动）。
- 不引入配置版本号/迁移步。
- 不改 `workflow.md`、`spec/**` 的 `--force` 覆盖语义。
