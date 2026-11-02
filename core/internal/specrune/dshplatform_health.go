package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DshBuildVersion 是铺装 CLI 的构建版本，构建链经 -ldflags 与 main.version
// 同源注入（Taskfile LDFLAGS）。dev 构建（go test / go run 无注入）为空，
// 此时 stamp 写入跳过——比对闸门只对正式构建生效，dev 形态由消费端降级。
var DshBuildVersion string

// 本文件是 fork 自有的 init --dsh 收尾体检收敛点（任务
// 10-29-dsh-plugin-dist-health 的 0 入侵架构约束）：#1–#4 的全部逻辑住这里，
// 上游文件 InstallDshPlatform 只在尾部加一行调用——别把新逻辑写回上游面。

// dshAssemblyTargetLine 报告本次装配落位（home/profile）与 env 来源链。
//
// 动机（10-29 #4 实证）：DSH_PROFILE 在会话里被设过，init 就会把 patch 写进
// 非预期 profile（desktop1 实录）——GUI 实际加载的 profile 与装配目标错位，
// 插件「装了但不生效」。env 钉了非默认值时输出加 ⚠ 高亮，让错位在装配当场
// 可见，而不是事后排查。
//
// 纯函数（env 经参数传入）便于三形态单测；IO 包装另取。
func dshAssemblyTargetLine(home, homeEnv, profileEnv string) (line string, warned bool) {
	homeSrc := "$DSH_HOME=" + homeEnv
	if homeEnv == "" {
		homeSrc = "默认 ~/.dsh"
	}
	profile, profValid := dshProfileName(profileEnv)
	profSrc := "$DSH_PROFILE=" + profileEnv
	// 非默认 profile 是错位高发面（desktop1/desktop2 并存时）；home 被钉是
	// 双 home 工作流（~/.specrune-harness ↔ ~/.dsh）的正常形态，不告警。
	if profileEnv == "" {
		profSrc = "默认 " + dshDefaultProfile
	} else if !profValid {
		warned = true
		profSrc += "（非法名，已按默认 " + dshDefaultProfile + " 处理；DSH 会拒绝启动）"
	} else if profile != dshDefaultProfile {
		warned = true
	}
	prefix := ""
	if warned {
		prefix = "⚠ 非默认 profile：GUI 可能加载的是别的 profile——"
	}
	return fmt.Sprintf("%s装配 → %s/profiles/%s（来源：DSH_HOME %s / DSH_PROFILE %s）",
		prefix, home, profile, homeSrc, profSrc), warned
}

// dshPostInstallHealth 是装配收尾体检的统一入口，按执行顺序：
// 目标报告 → 链接体检 → 双 home 互查 → managed 块回读 → 版本戳写入。
// 挂点是 InstallDshPlatform 尾部一行（上游文件唯一新增侵入，
// 白名单 fork-sync-sop §3 登记）。
func dshPostInstallHealth(res *PlatformInstallResult) {
	homeEnv := strings.TrimSpace(os.Getenv("DSH_HOME"))
	profEnv := strings.TrimSpace(os.Getenv("DSH_PROFILE"))
	line, _ := dshAssemblyTargetLine(dshBaseDir(), homeEnv, profEnv)
	res.Notes = append(res.Notes, line)
	// 目录一律取 DshProfilePath 的父级：与装配、回读、版本戳同一基准，
	// 不在本函数里另算一遍 profile 名（算重了会跟 DshProfilePath 的默认值漂移）。
	linkDir := filepath.Dir(DshProfilePath())
	res.Notes = append(res.Notes, dshProfileLinkHealth(linkDir, dshMarketInstalled(linkDir))...)
	if hint := dshOtherHomeHint(dshBaseDir()); hint != "" {
		res.Notes = append(res.Notes, hint)
	}
	dshVerifyProfileBlock(res)
	dshWriteVersionStamp(res)
}

// dshVerifyProfileBlock 回读刚写的 profile patch，确认 managed 块的首尾标记都在。
//
// 动机：曾出现 managed 段与整个中立目录一起消失、而 init 一路报成功的情况
// （2026-11-01，splice 七分支测下来都对，没定位到删除者）。与其猜，不如装完
// 当场对账——块不在就点名，别让用户下次开面板才发现插件没挂上。
func dshVerifyProfileBlock(res *PlatformInstallResult) {
	abs := DshProfilePath()
	raw, err := os.ReadFile(abs)
	if err != nil {
		res.Notes = append(res.Notes, "⚠ profile patch 回读失败 → "+dshHomeDisplay(abs)+": "+err.Error())
		return
	}
	// 首尾标记都要在：只有首标记是残块，splice 不知道边界，同样等于没挂上。
	if !strings.Contains(string(raw), dshBlockStart) || !strings.Contains(string(raw), dshBlockEnd) {
		res.Notes = append(res.Notes, "⚠ profile patch 回读不到完整的 specrune managed 块 → "+dshHomeDisplay(abs)+"：挂载可能被外部清掉，重跑 init --dsh")
		return
	}
	res.Notes = append(res.Notes, "profile patch 回读 → managed 块在位")
}

// dshVersionStampRel 是中立目录里的 CLI 版本戳（相对 POSIX）。刻意在
// dshNeutralFiles 清单外：嵌入资产表不动（0 侵入），update 面只管清单内
// 文件，清单外不清理（实证见任务记录）。
const dshVersionStampRel = "specrune/.cli-version-stamp"

// dshWriteVersionStamp 把铺装 CLI 的构建版本写进中立目录 stamp。面板的
// version 路由读它与 spawn 的 CLI 版本对账——跨代组合（资产新 CLI 旧或
// 反之）在徽标悬停里显式告警（10-29 #1：v0.8.0 资产与 v0.6.2 CLI 共存
// 5 天无人察觉）。
func dshWriteVersionStamp(res *PlatformInstallResult) {
	if DshBuildVersion == "" {
		res.Notes = append(res.Notes, "版本戳 → 跳过（dev 构建无注入，对账闸门降级）")
		return
	}
	abs := filepath.Join(dshBaseDir(), filepath.FromSlash(dshVersionStampRel))
	if err := os.WriteFile(abs, []byte(DshBuildVersion), 0o644); err != nil {
		res.Notes = append(res.Notes, "⚠ 版本戳写入失败 → "+dshHomeDisplay(abs)+": "+err.Error())
		return
	}
	res.Notes = append(res.Notes, "版本戳 → "+DshBuildVersion+"（面板据此对账资产/CLI 代际）")
}

// dshOtherHomeHint 装配落一个常见 home 时互查另一个：对方存在 specrune
// 中立目录则提示，并按「两边 plugin.js 内容是否逐字一致」判同代——两边
// 都是 CLI 嵌入资产铺的，一致即同代，比版本串比对更直接（不依赖 stamp）。
//
// 动机（10-29 #2 实证）：DSH NEXT 分发 app 默认 ~/.specrune-harness、从 DSH
// 会话终端启动继承 ~/.dsh——GUI 从哪启动决定用哪个，单装一处另一处静默
// 旧版。只提示不自动装（跨 home 写入风险大于收益）。
func dshOtherHomeHint(thisHome string) string {
	userHome := dshHomeDir()
	pairs := [][2]string{
		{filepath.Join(userHome, ".dsh"), filepath.Join(userHome, ".specrune-harness")},
		{filepath.Join(userHome, ".specrune-harness"), filepath.Join(userHome, ".dsh")},
	}
	var other string
	for _, p := range pairs {
		if p[0] == thisHome {
			other = p[1]
			break
		}
	}
	if other == "" {
		return "" // 自定义 home 无互查对象
	}
	otherPlugin := filepath.Join(other, "specrune", "plugin.js")
	if _, err := os.Stat(otherPlugin); err != nil {
		return "" // 对方没装过，无事
	}
	thisPlugin := filepath.Join(thisHome, "specrune", "plugin.js")
	if fileBytesEqual(thisPlugin, otherPlugin) {
		return "双 home 互查 → " + other + " 也装有 specrune（同代资产）"
	}
	return "⚠ 双 home 互查 → " + other + " 的 specrune 资产与本次装配不同代——GUI 从那边启动会加载旧插件。同步：DSH_HOME=" + other + " specrune init --dsh"
}

// fileBytesEqual 逐字节比对两文件；任一读失败返回 false（按不同代处理，
// 体检口径宁可多提示）。
func fileBytesEqual(a, b string) bool {
	ra, ea := os.ReadFile(a)
	rb, eb := os.ReadFile(b)
	return ea == nil && eb == nil && string(ra) == string(rb)
}

// dshProfileLinkHealth 体检 profile node_modules 里两个 specrune 包的链接
// 健康，返回报告行。
//
// 动机（10-29 #3 实证）：node_modules 是 pnpm link: symlink → 中立目录，
// 中立目录被删/未建时链接静默断掉——插件列表照常显示但打不开（10-28
// ~/.dsh 断链实录，一天半无人发现）。三态覆盖：健康（symlink 且目标在）、
// 断链（symlink 但目标不在，修复=重跑 init --dsh 重建中立目录）、实体目录
// （旧装配直拷形态，与「中立目录唯一真源」相悖）。
// market 表示该 profile 是否由 npm/pnpm 市场实装——单看目录分不出实目录是
// 市场装的还是旧装配直拷的，所以由调用方传入。
func dshProfileLinkHealth(profileDir string, market bool) []string {
	type st int
	const (
		stMissing st = iota
		stBroken
		stDir
		stOK
	)
	worst := stMissing
	for _, name := range []string{"specrune-dsh-host", "specrune-panel"} {
		p := filepath.Join(profileDir, "node_modules", name)
		info, err := os.Lstat(p)
		if err != nil {
			continue // 未装不是病：首装前 pnpm 段另有 Notes
		}
		s := stMissing
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			if _, err := os.Stat(p); err == nil {
				s = stOK
			} else {
				s = stBroken
			}
		case info.IsDir():
			s = stDir
		}
		if s > worst {
			worst = s
		}
	}
	switch worst {
	case stOK:
		return []string{"链接体检 → node_modules 两个 specrune 包均健康（symlink → 中立目录）"}
	case stDir:
		// 市场实装（npm/pnpm 装的是实体目录）本来就是实体，link 编排对它跳过，
		// 重跑 init 也变不成 symlink——不告警，否则修复建议自相矛盾。
		if market {
			return []string{"链接体检 → 市场实装形态（实体目录），不参与 link 编排"}
		}
		return []string{"⚠ 链接体检 → profile node_modules 里是实体目录（旧装配直拷形态），非中立目录唯一真源。修复：重跑 specrune init --dsh 统一为 link 形态"}
	case stBroken:
		return []string{"⚠ 断链体检 → profile node_modules 有 symlink 指向不存在的目标（中立目录被删/未建）：插件会静默不加载。修复：重跑 specrune init --dsh"}
	}
	return []string{"链接体检 → profile node_modules 未发现 specrune 包（若刚装完 pnpm add 失败，见上方装包 Note）"}
}
