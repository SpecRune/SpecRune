# Implement

## 顺序清单

- [ ] 1. `platform_registry.go`：把 `DirImpliesInstalled` 接口改名为 `InstalledMarker`，方法改为
      `InstalledByMarker(cwd string) bool`；把 `configDirImpliesInstalled(p)` 改为
      `installedByMarker(p, cwd)`。同步更新接口注释里的「目录存在即已装」措辞。
- [ ] 2. `managedpaths.go` `ConfiguredPlatforms`：第二个依据改成调用 `installedByMarker(p, cwd)`，
      并更新函数注释（双依据 → 清单 + 痕迹）。
- [ ] 3. 四个 adapter 实现 `InstalledByMarker`，删掉旧的 `ConfigDirImpliesInstalled`：
      - `ccplatform_install.go`：`.claude/commands/specrune-*.md` 或 settings.json hooks 含 `HookCommand`。
      - `ocplatform_install.go`：`.opencode/plugins/specrune.ts`。
      - `piplatform_install.go`：`.pi/extensions/specrune/index.ts` 或 `.pi/prompts/specrune-*.md`
        或 settings.json `extensions` 含 `ExtensionMount`。
      - `codexplatform_install.go`：`.codex/hooks.json` 含 `specrune codex-hook`，或任一我们登记的
        `.codex/agents/<name>.toml` 存在。
- [ ] 4. 判据实现放各 adapter 自己的文件尾部（平台名只允许出现在 adapter 文件里），不新建公共文件。
      每个 adapter 内的标记探测必须是纯只读 + 容错（读不到/非法 JSON 一律 false）。
- [ ] 5. `manifest_state_test.go` `TestCorruptManifestStillYieldsFullTemplateSet`：改为
      「清单损坏 + opencode 痕迹存在」形态，保留「共享技能仍纳入」断言。
- [ ] 6. 新增测试（放各 adapter 的 `*_test.go` 或统一放 `managedpaths_test.go`）：
      - 空目录 → 四平台都不认领；
      - 只有他人内容 → 不认领（每平台一例）；
      - 各平台每种痕迹 → 认领（每平台每种痕迹一例）；
      - 清单有键但无痕迹 → 仍认领（清单权威）。
- [ ] 7. 新增 update 级回归测试（`core/internal/cli/` 或 trellis）：空仓库跑 `UpdateTemplateSet`
      不含任何平台路径；并断言 `AnalyzeChanges` 后无 New 的平台文件。
- [ ] 8. `.specrune/spec/backend/storage-guidelines.md#platform-detection`：改写契约。

## 验证命令

```bash
cd core && go build ./... && go test ./...
gofmt -l ./internal
cd .. && go vet ./core/...
```

## 风险文件 / 回滚点

- `core/internal/trellis/managedpaths.go`：判据收敛点，改错会让 update 什么都不认领。
  回滚点：单文件 revert。
- `core/internal/trellis/platform_registry.go`：接口改名会影响四个 adapter，编译期即可发现。
- **回归风险最高**：`TestCorruptManifestStillYieldsFullTemplateSet` 与所有依赖
  「`InitProject` 后目录存在即认领」的测试——`InitProject` 会写入真实资产，痕迹应当存在，
  但若某平台 `Templates()` 与 `Install()` 落位不一致，测试会红。红了先核对落位是否真的写过。

## 实施前检查

- [ ] 确认 `codexplatform.Agents()` 的文件名不与用户自建 agent 撞名（判据只查我们登记的名字）。
- [ ] 确认 `.pi/prompts/specrune-*.md` 的 glob 不会匹配用户文件（前缀判断用 `specrune-`）。
- [ ] 确认判据函数不写盘、不调 `fileExists` 以外的散装 IO。
