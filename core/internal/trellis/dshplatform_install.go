package trellis

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/trellis/dshplatform"
)

// dshplatform_install —— DSH 桌面宿主的平台装配（fork 自有）。
//
// 与其余四平台的形态差异（design D2）：DSH 的插件挂载点不在仓库内，而在
// 家目录 `~/.dsh/profiles/<profile>/cordis.patch.yml` 的 managed 块里，块内
// 含指向本项目的绝对路径。清单/recorder 均以仓库相对路径为键，家目录文件
// 进不了那本账——幂等与卸载以**标记注释块**为记账单元：块存在则整体替换
// （路径变了刷新，没变则零 diff），删块即卸载。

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

// DshProfilePath 返回当前 profile 的 patch 文件路径（家目录，仓库外）。
func DshProfilePath() string {
	profile := strings.TrimSpace(os.Getenv("DSH_PROFILE"))
	if profile == "" {
		profile = dshDefaultProfile
	}
	return filepath.Join(dshHomeDir(), ".dsh", "profiles", profile, "cordis.patch.yml")
}

// dshAbs 返回绝对化路径（失败退 Clean；不复用 sessionctx 的 mustAbs——那是
// 任务引用解析，语义不同）。
func dshAbs(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	return filepath.Clean(abs)
}

// dshDefaultProfileHeader 是新建 patch 文件时的头注释（与 DSH 自建文件同文），
// 保证文件形态与宿主产物一致、最小可解析。
const dshDefaultProfileHeader = `# Your patch layer for this dsh profile, applied after every bundle layer:
# a top-level YAML array of loader patch entries (id-targeted config
# overrides, disables, and insert lists; ` + "`!!js`" + ` expressions allowed).
`

// DshManagedBlock 生成挂在 profile 里的 managed 块（含首尾标记行）。
//
// 插件直挂项目内绝对路径：cordis-plugin-include 间接包含在真实桌面宿主里
// 静默失效（loader 只挂内置 cordis:include，该包作普通条目不激活且无日志），
// 直挂即刻可用——这是 10-15 排查的直接结论，别改成 include 链。
func DshManagedBlock(repoRoot string) string {
	var b strings.Builder
	b.WriteString(dshBlockStart + "\n")
	b.WriteString("# 由 specrune init --dsh 写入。插件直挂项目内绝对路径：cordis-plugin-include\n")
	b.WriteString("# 间接包含在真实桌面宿主里静默失效（loader 只挂内置 cordis:include，该包作为\n")
	b.WriteString("# 普通条目不激活、日志无痕迹），直挂即刻可用。换机器/换 clone 位置后重跑\n")
	b.WriteString("# specrune init --dsh 刷新此行。\n")
	b.WriteString("- insert:\n")
	fmt.Fprintf(&b, "    - id: specrune\n      name: %q\n      config: {}\n",
		filepath.Join(dshAbs(repoRoot), dshplatform.PluginRelPath))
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
	b.WriteString(dshBlockEnd + "\n")
	return b.String()
}

// upsertDshProfileBlock 把 managed 块写进当前 profile 的 patch 文件。
//
// 三种情形：文件不存在 → 带默认头新建；文件存在且已有块 → 整体替换（块外
// 内容一字不动）；文件存在但无块 → 追加到文件末尾。返回 action 供安装结果
// 汇报（created / updated / unchanged）。
func upsertDshProfileBlock(repoRoot string) (string, error) {
	path := DshProfilePath()
	block := DshManagedBlock(repoRoot)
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

// InstallDshPlatform 把 DSH 集成落进项目并挂上 profile。
func InstallDshPlatform(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error) {
	res := &PlatformInstallResult{}

	files := map[string]string{dshplatform.PluginRelPath: dshplatform.PluginSource()}
	for _, agent := range dshplatform.Agents() {
		files[dshplatform.AgentDir+"/"+agent.Name] = agent.Content
	}
	// 顺序稳定（插件 → agents 字典序）：安装清单要能用 diff 看。
	rels := make([]string, 0, len(files))
	for rel := range files {
		rels = append(rels, rel)
	}
	sortStrings(rels)
	for _, rel := range rels {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		existed := fileExists(abs)
		if existed && !force {
			// 只有磁盘内容与模板逐字节一致才重新认领：改过的文件重记哈希会把
			// 用户改动刷成基线，后续 update 静默覆盖（四平台同款门禁）。
			if raw, rerr := os.ReadFile(abs); rerr == nil && ComputeHash(string(raw)) == ComputeHash(files[rel]) {
				recorder.Record(rel)
			}
			res.Skipped = append(res.Skipped, rel)
			continue
		}
		if err := WriteFileAtomic(abs, []byte(files[rel]), 0o644); err != nil {
			return nil, fmt.Errorf("写入 %s 失败: %w", rel, err)
		}
		recorder.Record(rel)
		if existed {
			res.Updated = append(res.Updated, rel)
		} else {
			res.Created = append(res.Created, rel)
		}
	}

	action, err := upsertDshProfileBlock(repoRoot)
	if err != nil {
		// profile 写失败不回滚项目内文件：半装状态重跑 init 即可收敛，
		// 而项目文件本身是自洽的（plugin/agents 已就位，只是宿主还没挂上）。
		res.Notes = append(res.Notes, "DSH profile 挂载未完成: "+err.Error())
		return res, nil
	}
	switch action {
	case "created":
		res.Notes = append(res.Notes, "已创建 DSH profile patch: "+DshProfilePath())
	case "updated":
		res.Notes = append(res.Notes, "已更新 DSH profile patch: "+DshProfilePath())
	}
	return res, nil
}

// ---- 平台注册（platform.go registry） ----

// dshPlatform 把 DSH 的接线收进平台 registry。
type dshPlatform struct{}

func (dshPlatform) ID() string { return "dsh" }
func (dshPlatform) Desc() string {
	return "DSH 桌面宿主插件与子代理（.dsh/ + profile 挂载）"
}
func (dshPlatform) DefaultOn() bool     { return false }
func (dshPlatform) DisplayName() string { return "DSH" }
func (dshPlatform) ConfigDir() string   { return dshplatform.PlatformDir }

func (dshPlatform) Install(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error) {
	return InstallDshPlatform(repoRoot, force, recorder)
}

// Templates 登记项目内落位：插件与三个代理定义。
//
// profile patch 在家目录，不在这张表里——表的键是仓库相对路径，家目录文件
// 的记账单元是 managed 块本身（见文件头注释）。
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
// profile patch 的 specrune managed 块。uninstall 在仓库清理后经
// ScrubHomeManagedFiles 擦除——家目录文件走不了仓库相对路径的
// StructuredFileSpec 通道（见文件头注释）。注意路径取**当下**的
// DSH_PROFILE：与安装时同环境卸载即同 profile；跨 profile 卸载留待
// 用户按 managed 块标记行自删（块首标记自带卸载指引）。
func (dshPlatform) HomeManagedFiles() []HomeManagedFile {
	p := DshProfilePath()
	display := p
	if home := dshHomeDir(); home != "" {
		if rel, err := filepath.Rel(home, p); err == nil && !strings.HasPrefix(rel, "..") {
			display = "~/" + filepath.ToSlash(rel)
		}
	}
	return []HomeManagedFile{{
		Path:    display,
		AbsPath: p,
		Reason:  "擦除 DSH profile 的 specrune managed 块（块外内容保留）",
		Scrub:   ScrubDshProfile,
	}}
}

func init() { RegisterPlatform(dshPlatform{}) }
