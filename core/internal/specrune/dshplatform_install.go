package specrune

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/specrune/dshplatform"
)

// dshplatform_install —— DSH 桌面宿主的平台装配（fork 自有）。
//
// 与其余四平台的形态差异：DSH 唯一从机器级 profile 读配置，项目内副本没有
// 功能，所以插件+agents 住在**中立目录** `~/.dsh/specrune/`（10-16 design
// D1/D2），profile 受管块指向该机器级绝对路径——指针不再跟最新 init 的项目
// 走，删项目不影响别处的挂载。清单/recorder 均以仓库相对路径为键，家目录
// 资产进不了那本账——profile 以**标记注释块**为记账单元（块存在则整体替换，
// 删块即卸载），中立目录经 HomeManagedFiles 的 WholeDir 条目整目录清理。

// ---- profile managed 块 ----

// DSH profile managed 块的标记行。
//
// 必须与既有手工块逐字一致（含全角括注）：本仓库的块是手工写的，标记行
// 对不上就认领不了它，重跑 init 会插出第二个块。
const (
	dshBlockStart = "# --- specrune managed（删除下面这条 insert 即可卸载）---"
	dshBlockEnd   = "# --- end specrune managed ---"
)

// dshDefaultProfile 是未设 DSH_PROFILE 时的 profile 名。
//
// DSH 自身会导出 DSH_PROFILE（已实证），桌面宿主的默认 profile 叫 desktop。
const dshDefaultProfile = "desktop"

// dshHomeDir 返回用户主目录。测试通过改 HOME 覆盖。
func dshHomeDir() string {
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return h
	}
	return os.Getenv("HOME")
}

// dshBaseDir 返回 DSH 领地目录（默认 ~/.dsh）。
//
// 对齐 dsh-home-paths 语义（DSH 自身解析 home 的权威顺序）：显式 $DSH_HOME
// **本身就是数据根**（整体替换 ~/.dsh，不是再叠一层 .dsh）。DSH 会把 DSH_HOME
// 导出到会话 shell——在 DSH 会话里跑 init --dsh 时，装配必须落到 dsh 实际
// 在用的那个根，否则装进另一个 home 的插件永远不加载。
func dshBaseDir() string {
	if v := strings.TrimSpace(os.Getenv("DSH_HOME")); v != "" {
		return v
	}
	return filepath.Join(dshHomeDir(), ".dsh")
}

// dshNeutralDir 返回机器级中立目录 `<dshBaseDir>/specrune`（design D1）。
//
// 与 profile 同在 DSH 领地内：卸载/排查时一个域看完。插件读 agents 用
// MODULE_DIR 相对路径，目录内自包含，与项目位置无关。
func dshNeutralDir() string {
	return filepath.Join(dshBaseDir(), "specrune")
}

// DshProfilePath 返回当前 profile 的 patch 文件路径（家目录，仓库外）。
func DshProfilePath() string {
	name, _ := dshProfileName(os.Getenv("DSH_PROFILE"))
	return filepath.Join(dshBaseDir(), "profiles", name, "cordis.patch.yml")
}

// dshDefaultProfileHeader 是新建 patch 文件时的头注释（与 DSH 自建文件同文），
// 保证文件形态与宿主产物一致、最小可解析。
const dshDefaultProfileHeader = `# Your patch layer for this dsh profile, applied after every bundle layer:
# a top-level YAML array of loader patch entries (id-targeted config
# overrides, disables, and insert lists; ` + "`!!js`" + ` expressions allowed).
`

// DshManagedBlock 生成挂在 profile 里的 managed 块（含首尾标记行）。
//
// 插件直挂机器级中立目录的绝对路径（design D1）：cordis-plugin-include 间接
// 包含在真实桌面宿主里静默失效（loader 只挂内置 cordis:include，该包作普通
// 条目不激活且无日志），直挂即刻可用——这是 10-15 排查的直接结论，别改成
// include 链。中立路径只随 home 变，不随项目变。
func DshManagedBlock() string {
	var b strings.Builder
	b.WriteString(dshBlockStart + "\n")
	b.WriteString("# 由 specrune init --dsh 写入。插件住在机器级中立目录 ~/.dsh/specrune/，\n")
	b.WriteString("# profile 块只指这一处，与任何项目的生死解耦。cordis-plugin-include 间接\n")
	b.WriteString("# 包含在真实桌面宿主里静默失效（loader 只挂内置 cordis:include，该包作为普通\n")
	b.WriteString("# 条目不激活、日志无痕迹），故直挂。换机器后重跑 specrune init --dsh 刷新此行。\n")
	b.WriteString("- insert:\n")
	// 裸包名（而非绝对路径）：理由见 dshplatform_extra.go 的 dshPluginName。
	fmt.Fprintf(&b, "    - id: specrune\n      name: %q\n      config: {}\n", dshPluginName())
	b.WriteString("    # 三个角色各挂一个 subagent 工具实例。DSH 把「选哪个 provider」放在配置里\n")
	b.WriteString("    # （Config.provider 是必填字符串），工具参数里没有角色位——所以一个 provider\n")
	b.WriteString("    # 只能是一个角色，三个角色就是三个实例，toolName 各异以便模型区分。\n")
	b.WriteString("    # maxDepth 用 provider-managed：递归预算交给本地 provider 背后的 DSH 运行时，\n")
	b.WriteString("    # 而不是由这一层再设一道（设了会要求 provider 声明 depthLimit 能力）。\n")
	for _, role := range []string{"implement", "check", "research"} {
		fmt.Fprintf(&b, "    - id: specrune-subagent-%s\n", role)
		b.WriteString("      name: \"@deepseek-ai/dsh-tool-subagent\"\n")
		fmt.Fprintf(&b, "      config:\n        provider: specrune-%s\n        toolName: specrune_%s\n        maxDepth: provider-managed\n",
			role, role)
	}
	// 面板挂载（fork 追加，内容见 dshExtraManagedLines）。
	b.WriteString(dshExtraManagedLines())
	b.WriteString(dshBlockEnd + "\n")
	return b.String()
}

// upsertDshProfileBlock 把 managed 块写进当前 profile 的 patch 文件。
//
// 三种情形：文件不存在 → 带默认头新建；文件存在且已有块 → 整体替换（块外
// 内容一字不动）；文件存在但无块 → 追加到文件末尾。返回 action 供安装结果
// 汇报（created / updated / unchanged）。
func upsertDshProfileBlock() (string, error) {
	path := DshProfilePath()
	block := DshManagedBlock()
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if merr := os.MkdirAll(filepath.Dir(path), 0o755); merr != nil {
			return "", fmt.Errorf("创建 DSH profile 目录失败: %w", merr)
		}
		content := dshDefaultProfileHeader + "\n" + block
		if werr := WriteFileAtomic(path, []byte(content), 0o644); werr != nil {
			return "", fmt.Errorf("写入 %s 失败: %w", path, werr)
		}
		return "created", nil
	}
	if err != nil {
		return "", fmt.Errorf("读取 %s 失败: %w", path, err)
	}

	next, action, uerr := spliceDshBlock(string(raw), block)
	if uerr != nil {
		return "", fmt.Errorf("%s: %w", path, uerr)
	}
	if action == "unchanged" {
		return action, nil
	}
	if werr := WriteFileAtomic(path, []byte(next), 0o644); werr != nil {
		return "", fmt.Errorf("写入 %s 失败: %w", path, werr)
	}
	return action, nil
}

// spliceDshBlock 在 patch 文件内容里替换/插入 managed 块，返回新内容与动作。
//
// 只有首标记没有尾标记（或顺序颠倒）视为残块：不知道块边界在哪里，盲写会
// 把用户条目卷进去，宁可报错让人工收拾。
func spliceDshBlock(current, block string) (string, string, error) {
	lines := strings.Split(current, "\n")
	start, end := -1, -1
	for i, line := range lines {
		if strings.TrimSpace(line) == dshBlockStart {
			start = i
		}
		if strings.TrimSpace(line) == dshBlockEnd {
			end = i
		}
	}
	switch {
	case start >= 0 && end >= start:
		replacement := strings.TrimSuffix(block, "\n")
		next := append([]string{}, lines[:start]...)
		next = append(next, strings.Split(replacement, "\n")...)
		next = append(next, lines[end+1:]...)
		joined := strings.Join(next, "\n")
		if joined == current {
			return current, "unchanged", nil
		}
		return joined, "updated", nil
	case start >= 0 || end >= 0:
		return "", "", fmt.Errorf("managed 块标记不完整（只有首标记或尾标记），已保留原文件，请手工处理")
	default:
		// 无块：追加到末尾，前面补一个空行与既有条目隔开。
		sep := ""
		if current != "" && !strings.HasSuffix(current, "\n") {
			sep = "\n"
		}
		return current + sep + "\n" + block, "updated", nil
	}
}

// ScrubDshProfile 擦除 DSH profile patch 文件里的 specrune managed 块。
//
// 卸载语义（design D2）：删块即卸载，块外内容一律保留。剩下的全是注释行与
// 空行时标 FullyEmpty——那种文件等价于空数组，整个删掉不丢任何用户配置。
func ScrubDshProfile(content string) ScrubResult {
	lines := strings.Split(content, "\n")
	start, end := -1, -1
	for i, line := range lines {
		if strings.TrimSpace(line) == dshBlockStart {
			start = i
		}
		if strings.TrimSpace(line) == dshBlockEnd {
			end = i
		}
	}
	if start < 0 || end < start {
		// 没有完整块（包括残块）：不知道边界，原样返回不动。
		return ScrubResult{Content: content, FullyEmpty: false}
	}
	kept := append(append([]string{}, lines[:start]...), lines[end+1:]...)
	onlyComments := true
	for _, line := range kept {
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "#") {
			onlyComments = false
			break
		}
	}
	out := strings.TrimRight(strings.Join(kept, "\n"), "\n")
	if out != "" {
		out += "\n"
	}
	return ScrubResult{Content: out, FullyEmpty: onlyComments}
}

// ---- 平台安装 ----

// dshNeutralFiles 返回中立目录内的文件表（目录内相对 POSIX 路径 → 内容）。
func dshNeutralFiles() map[string]string {
	files := map[string]string{"plugin.js": dshplatform.PluginSource()}
	for _, agent := range dshplatform.Agents() {
		files["agents/"+agent.Name] = agent.Content
	}
	// fork 追加项，见 dshplatform_extra.go
	maps.Copy(files, dshExtraNeutralFiles())
	return files
}

// dshHomeDisplay 把家目录绝对路径折成 ~/ 前缀展示形态（折不动就原样返回）。
func dshHomeDisplay(p string) string {
	if home := dshHomeDir(); home != "" {
		if rel, err := filepath.Rel(home, p); err == nil && !strings.HasPrefix(rel, "..") {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return p
}

// removeManifestKeys 从清单里摘除键（不存在则无操作）。
//
// 存量迁移专用：项目内 .dsh/ 的授权条目不摘掉，update 会按「清单有该平台」
// 把已迁移删除的文件当 New 重新铺回项目里。
func removeManifestKeys(repoRoot string, keys []string) error {
	hashes := LoadHashes(repoRoot)
	changed := false
	for _, k := range keys {
		if _, ok := hashes[k]; ok {
			delete(hashes, k)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return SaveHashes(repoRoot, hashes)
}

// InstallDshPlatform 把 DSH 集成装到机器级中立目录并挂上 profile。
//
// 项目足迹为零（design D2）：plugin.js + agents 落 `~/.dsh/specrune/`，
// 项目内不再写 .dsh/；存量项目检出旧 .dsh/ 时按内容迁移（一致→清理，
// 被改→保留+告警），profile 一律重指中立路径。recorder 参数保留是为
// Platform 接口签名统一——家目录资产走 HomeManagedFile 记账，不进仓库清单。
func InstallDshPlatform(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error) {
	res := &PlatformInstallResult{}

	// D3：DSH 领地缺失只提示不闸门——必须在创建中立目录之前探测，否则探测
	// 到的是自己刚建的目录。块照写，装好 DSH 即生效。
	// 探测基准必须与装配基准同源（dshBaseDir）：只拼 dshHomeDir 的话，DSH_HOME
	// 指向别处而 HOME/.dsh 不存在时会误报未安装。
	if _, err := os.Stat(dshBaseDir()); os.IsNotExist(err) {
		// 文案跟着 dshBaseDir 走：写死 ~/.dsh 时，DSH_HOME 指错地方的用户会去查家目录。
		res.Notes = append(res.Notes, "未检测到 "+dshHomeDisplay(dshBaseDir())+"（DSH 可能未安装）：配置照写，装好 DSH 后即生效")
	}

	// ---- 中立目录落盘 ----
	files := dshNeutralFiles()
	rels := make([]string, 0, len(files))
	for rel := range files {
		rels = append(rels, rel)
	}
	sortStrings(rels)
	neutral := dshNeutralDir()
	for _, rel := range rels {
		abs := filepath.Join(neutral, filepath.FromSlash(rel))
		existed := fileExists(abs)
		if existed && !force {
			if raw, rerr := os.ReadFile(abs); rerr == nil && ComputeHash(string(raw)) == ComputeHash(files[rel]) {
				res.Skipped = append(res.Skipped, rel)
				continue
			}
			// 用户改过中立目录里的文件：不覆盖（四平台同款门禁），点名告警。
			res.Skipped = append(res.Skipped, rel)
			res.Notes = append(res.Notes, "保留被改过的 "+dshHomeDisplay(abs)+"（不覆盖用户改动；如需重置请删除该文件后重跑 init --dsh）")
			continue
		}
		if merr := os.MkdirAll(filepath.Dir(abs), 0o755); merr != nil {
			return nil, fmt.Errorf("创建 %s 失败: %w", filepath.Dir(abs), merr)
		}
		if werr := WriteFileAtomic(abs, []byte(files[rel]), 0o644); werr != nil {
			return nil, fmt.Errorf("写入 %s 失败: %w", dshHomeDisplay(abs), werr)
		}
		if existed {
			res.Updated = append(res.Updated, rel)
		} else {
			res.Created = append(res.Created, rel)
		}
	}

	// ---- 存量项目内 .dsh/ 迁移（design D2）----
	legacy := map[string]string{
		dshplatform.PluginRelPath: dshplatform.PluginSource(),
	}
	for _, agent := range dshplatform.Agents() {
		legacy[dshplatform.AgentDir+"/"+agent.Name] = agent.Content
	}
	legacyRels := make([]string, 0, len(legacy))
	for rel := range legacy {
		legacyRels = append(legacyRels, rel)
	}
	sortStrings(legacyRels)
	var removedKeys []string
	for _, rel := range legacyRels {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		raw, rerr := os.ReadFile(abs)
		if os.IsNotExist(rerr) {
			continue
		}
		if rerr != nil {
			return nil, fmt.Errorf("读取存量 %s 失败: %w", rel, rerr)
		}
		// 无论一致与否，项目内的授权都要摘：一致的被删、被改的不再归我们管，
		// 留着清单键 update 会把已迁走的文件铺回来。
		removedKeys = append(removedKeys, rel)
		if string(raw) == legacy[rel] {
			if rmerr := os.Remove(abs); rmerr != nil {
				return nil, fmt.Errorf("清理存量 %s 失败: %w", rel, rmerr)
			}
			res.Notes = append(res.Notes, "已清理存量 "+rel+"（插件已迁至机器级 "+dshHomeDisplay(neutral)+"）")
			continue
		}
		res.Notes = append(res.Notes, "保留被改过的 "+rel+"（内容与模板不一致，不覆盖）；profile 已重指 "+dshHomeDisplay(neutral))
	}
	if len(removedKeys) > 0 {
		if merr := removeManifestKeys(repoRoot, removedKeys); merr != nil {
			res.Notes = append(res.Notes, "清单键摘除未完成（重跑 init --dsh 收敛）: "+merr.Error())
		}
		// 空的 .dsh/agents 顺手清掉；.dsh/ 本身是受管根不删（CleanupEmptyDirs
		// 的既有闸门），空壳留给 git 状态一条可解释的删除线。
		CleanupEmptyDirs(repoRoot, dshplatform.AgentDir)
	}

	action, err := upsertDshProfileBlock()
	if err != nil {
		// profile 写失败不回滚中立目录：半装状态重跑 init 即可收敛，而中立
		// 文件本身是自洽的（plugin/agents 已就位，只是宿主还没挂上）。
		res.Notes = append(res.Notes, "DSH profile 挂载未完成: "+err.Error())
		return res, nil
	}
	switch action {
	case "created":
		res.Notes = append(res.Notes, "已创建 DSH profile patch: "+DshProfilePath())
	case "updated":
		res.Notes = append(res.Notes, "已更新 DSH profile patch: "+DshProfilePath())
	}
	dshLinkAndHealth(res) // 本地 link 编排 + 装后体检，见 dshplatform_link.go
	return res, nil
}

// ---- 平台注册（platform.go registry） ----

// dshPlatform 把 DSH 的接线收进平台 registry。
type dshPlatform struct{}

func (dshPlatform) ID() string { return "dsh" }
func (dshPlatform) Desc() string {
	return "DSH 桌面宿主插件与子代理（机器级 ~/.dsh/specrune + profile 挂载）"
}
func (dshPlatform) DefaultOn() bool     { return false }
func (dshPlatform) DisplayName() string { return "DSH" }
func (dshPlatform) ConfigDir() string   { return dshplatform.PlatformDir }

func (dshPlatform) Install(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error) {
	return InstallDshPlatform(repoRoot, force, recorder)
}

// Templates 登记的是**历史落位**（10-16 中立化前的项目内四件）。
//
// 新装不写项目 .dsh/，这张表现在只剩两个作用：uninstall/prune 认领存量清单
// 里仍指向项目内 .dsh/ 的旧键（没跑过迁移的项目卸载时能删干净）；update 对
// 未迁移的存量项目维持旧行为。键一旦在迁移（InstallDshPlatform）时从清单
// 摘除，update 就不再铺回。
//
// profile patch 与中立目录都在家目录，不在这张表里——表的键是仓库相对路径，
// 家目录资产的记账单元是 managed 块与 HomeManagedFiles（见文件头注释）。
func (dshPlatform) Templates() map[string]string {
	out := map[string]string{dshplatform.PluginRelPath: dshplatform.PluginSource()}
	for _, a := range dshplatform.Agents() {
		out[dshplatform.AgentDir+"/"+a.Name] = a.Content
	}
	return out
}

func (dshPlatform) StructuredFileSpec() *StructuredFileSpec {
	// 项目内没有混合所有权文件（plugin.js / agents 整文件都是我们的）。
	// profile patch 的擦除走 HomeManagedFiles（家目录能力接口，见下）。
	return nil
}

// HomeManagedFiles 申报家目录受管文件（可选能力接口，dsh 是唯一实现者）：
// profile patch 的 specrune managed 块 + 机器级中立目录。uninstall 在仓库
// 清理后经 ScrubHomeManagedFiles 处理——家目录文件走不了仓库相对路径的
// StructuredFileSpec 通道（见文件头注释）。注意路径取**当下**的
// DSH_PROFILE：与安装时同环境卸载即同 profile；跨 profile 卸载留待
// 用户按 managed 块标记行自删（块首标记自带卸载指引）。
func (dshPlatform) HomeManagedFiles() []HomeManagedFile {
	neutral := dshNeutralDir()
	return []HomeManagedFile{
		{
			Path:    dshHomeDisplay(DshProfilePath()),
			AbsPath: DshProfilePath(),
			Reason:  "擦除 DSH profile 的 specrune managed 块（块外内容保留）",
			Scrub:   ScrubDshProfile,
		},
		{
			// 中立目录整目录归本工具（名字就是我们起的，PRD R5：Scrub 后
			// 整目录可删）；用户改过里面的文件不保护——那是我们的领地，
			// 卸载语义就是清场。
			Path:     dshHomeDisplay(neutral),
			AbsPath:  neutral,
			Reason:   "删除机器级中立目录（plugin.js + agents）",
			WholeDir: true,
		},
	}
}

func init() { RegisterPlatform(dshPlatform{}) }
