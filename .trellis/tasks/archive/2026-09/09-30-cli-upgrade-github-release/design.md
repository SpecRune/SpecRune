# Design — specrune upgrade

## 架构与边界

- 新文件 `core/internal/cli/upgrade.go`，在 `cli.go` dispatch switch 注册 `case "upgrade"`，help 文本同步补一行。
- 仅用 stdlib：`net/http`（下载）、`crypto/sha256` + `encoding/hex`（校验）、`encoding/json`（解析 release API）。不引入 go-selfupdate 等第三方库——依赖最小化符合规格 §10 的取向，且资产是裸二进制，无需解包库。
- 网络交互全部经 `upgradeHTTPClient`（`App` 上可覆盖的字段/包级变量）注入，测试用 `httptest.Server`，生产路径默认 `http.DefaultClient` 加总超时。

## 数据流

```
specrune upgrade [--check]
  → GET api.github.com/repos/jsfaint/SpecRune/releases/latest
  → 解析 {tag_name, assets[{name, browser_download_url}]}
  → compareVersion(local, tag)
      ├─ 相等且非 dev → 「已是最新」，exit 0
      └─ 需升级 → 选资产 specrune_<tag>_<GOOS>_<GOARCH>[.exe]
          → 下载 <二进制所在目录>/specrune.new.<pid>.tmp
          → 下载 checksums.txt → 比对 SHA256
             └─ 失败 → 删临时文件，报错退出 1（旧二进制未动）
          → chmod 0755（unix）
          → rename(当前exe → 同名+".old")；rename(新文件 → 当前exe)
          → 打印成功 + 建议 specrune update 同步模板
```

## 关键决策与权衡

- **Windows 替换用 rename 链**：Windows 禁止覆盖/删除运行中的 exe，但 rename 运行中的 exe 是允许的；「当前 exe→.old，新文件→原位」是唯一不需要外部进程的方案。`.old` 删除失败静默容忍（下次升级时重试覆盖）。
- **版本比较自写约 30 行**：剥离 `v` 前缀，按 `.` 分段数字比较，段数不齐补零；`-dev` / 无法解析的本地版本一律视为可升级。不引 semver 库——只需要有序比较，不需要 semver 约束求解。
- **checksums.txt 只防传损不防投毒**（未签名）：已知限制，写入 §29 说明；防投毒依赖 GitHub release 资产本身的完整性，超出本项目威胁模型（自用/小团队）。
- **临时文件放目标同目录**：保证 rename 同文件系统内原子；文件名带 pid 避免并发升级互踩。
- **裸路径取 `os.Executable()`**：升级的是「正在运行的这份二进制」，不是 PATH 搜索结果——避免 PATH 上有旧副本时升级错对象。

## 兼容性 / 迁移

- 无数据迁移；`.trellis/` 不受影响。旧版本二进制替换后，已 init 的项目由现有 `update` 命令负责模板演进（升级命令只提示，不代劳）。

## 回滚考虑

- 代码层：单文件 + 一行注册 + help 一行，revert 即可。
- 运行层：升级前旧二进制保留为 `.old`，手工改回文件名即可回滚（不做成命令，避免范围膨胀）。
