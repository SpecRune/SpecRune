# 设计：抽出 internal/install、internal/project、internal/doctor

## 关键决策

### 1. 方向定为 project → install，逐条断环

install 与 project 互指：install 只借了 project 两样小东西（`DefaultConfigYAML()` 静态字符串、`legacyupstream.go` 27 行常量），而 project 从 install 拿走大量受管路径/技能清单原语（`ValidateManagedRelativePath`/`AssertSafeManagedPath`/`AllManagedDirs`/`IsWindows`/`withinPath`/`LoadSkillsManifest` 等 20+ 处）。所以保留 `project → install`，把 install→project 的两处下沉：

- `DefaultConfigYAML()` 与 `DefaultGitignore()` 迁入 `config`（初始 `config.yaml`/`.gitignore` 文本属于配置领域，纯字符串零依赖；后者是实测中发现的另一条 install→project 边）。
- `legacyupstream.go` 的上游命名常量迁入 `disk`（`LegacyUpstreamPrefix` 等是磁盘上遗留标识的命名契约，disk 已有 `DirLegacyWorkflow` 类常量）。
- `specrune/helpers.go` 唯一函数 `pathExists` 唯一调用方属 project（`legacymigrate.go`），随 project 自持；`specrune` 剩 3 个包装文件。

### 2. 嵌入资产移到 `core/internal/install/assets`

`//go:embed skills/**` 的资产包是安装内容的一部分。落在 `specrune` 下会让 install/project/doctor/cli 都产生 `→specrune` 上行边，也让最终退役子任务多一次搬迁；迁到 `install/assets` 后方向检查把它视作 `install` 自身子包，`cli`/`doctor`/`project` 只需已有/新增的 `install` 边。

### 3. 组归属

- `prompt_surface.go` 归 doctor：注释明写「供 doctor 报告与减法评估使用」，`doctor.go` 直接在 `DoctorResult` 里输出 `PromptSurface`。
- `ablationstore.go` 归 project：`ablate`/`restore` 是项目级事务（抹掉/恢复工具在项目里的全部痕迹），依赖 install 的受管路径校验器（`project → install` 方向成立）。
- `templatehash.go` 留在 install：`.template-hashes.json` 清单由 install 自己读写；`project/scaffold.go` 导入 install 使用它，符合 `project → install`。
- `installchannel.go` 留在 install（判定 npm/独立二进制属于安装渠道），包余量够（6378 ≤ 7000，剩 622 行）。

### 4. 大文件拆分

只有两个文件 >1200：`skillsinstall.go` 1994、`updater.go` 1375，都在 install。按主题切成多个文件保留原语义（不得借机改逻辑），`archtest` 豁免表同步删这两项（反向断言会强制）。

### 5. 留在 specrune 的只有包装

4 个文件 310 行（`task_lifecycle.go`/`ops.go`/`rename.go`/`helpers.go`）与它们的集成测试，随 `01-02-retire-specrune-package` 迁到上层并删包。方向表可把 `specrune` 的允许边收窄到实际 import（`config,disk,session,task,workflow`）。跨切面门禁测试（agents_consistency、agenttext_gate、skilldocs_gate、review_mutation_gate 等）留在 specrune 改 assets 导入路径，退役子任务再处理。

### 6. 分支

从 `refactor/extract-workflow-session`（PR #251）切 `refactor/extract-install-project-doctor`，PR base 指向 `refactor/extract-workflow-session`（链 #247→#248→#249→#251→本任务）。

## 备选方案

- **反过来把 managed/技能清单原语并进 project，让 install 成为上层**：否决，project 侧 20+ 调用点要全改，且 `init` 会用安装清单，方向别扭。
- **assets 留在 specrune 不动，允许各包 import specrune**：否决，制造上行边而且退役子任务要再搬一次；现在的 assets 引用面只有 26 个文件，一次改完代价小。
- **为 install 拆分出新包（如 upgrade）压行数**：否决，6378 ≤7000 余量足够，不必新增第 10 个上下文包。
- **把 `installchannel.go`/`templatehash.go` 下沉 disk 换余量**：否决，余量够用；下沉只在真超限时做，避免把安装概念塞进底层。
- **`legacyupstream.go` 复制常量到 install**：否决，上游命名必须单一事实来源，复制迟早漂移。

## 提交序列

1. `DefaultConfigYAML` → config、`legacyupstream.go` → disk；assets 迁 `install/assets`；建 `install`/`doctor`/`project` 三包（含 `skillsinstall.go`/`updater.go` 拆分），`specrune` 余包装；方向表按实际边更新、尺寸豁免表删两项；`cli`/`ipc`/`mem` 来源引用改限定符与 assets 路径。
2. 测试按归属迁移/改限定符与 assets 导入路径；全仓测试函数数不减；`go test ./...`、`go vet`、`gofmt` 全绿。
3. 同步本任务直接涉及的规格锚点（最终收口仍归 retire 子任务）。

## 风险与回滚

- 风险点：`skillsinstall.go`/`updater.go` 拆文件时符号引用密集，拆完需跑对应测试；assets 路径改动波及 26 个文件（含 cwd 相对的 embed 测试）；`DefaultConfigYAML` 是跨工具共享文本，必须逐字节搬移。
- 回滚：每步一次提交，`git revert` 回上一绿；纯移动与拆文件分开。
- 不触碰：安装/升级/迁移/消融/体检语义、磁盘格式、输出文案。
