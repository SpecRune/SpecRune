package specrune

// 本文件装 fork 对 DSH 安装器追加的内容：profile 块的插件名、面板挂载行、
// 中立目录的附加文件，以及 DSH_PROFILE 名的归一与校验。
//
// 上游面的 dshplatform_install.go 只留调用行，其余逻辑全在这里，同步时那些
// 调用点不会随上游改动而冲突。

import (
	"strings"

	"specrune/internal/specrune/dshplatform"
)

// dshPluginName 返回 profile 块里 plugin 条目的 name。
//
// 用裸包名而不是中立目录的绝对路径：dsh-app-boot 的 readPluginMeta 只对 bare
// package name 读 locale/package.json 元数据，路径形态在插件列表里只剩
// file:// 路径、无标题描述（2026-10-17 实录）。包经 linkPackages 装进 profile
// workspace，裸名因此可解析。
func dshPluginName() string { return "specrune-dsh-host" }

// dshExtraManagedLines 返回 profile managed 块里 fork 追加的挂载行。
//
// 面板是客户端插件包：宿主半侧挂 lib/index.js，DSH 据同目录 package.json 的
// dsh.client 声明加载浏览器半侧。契约与踩坑见任务 10-16-dsh-embed-specrune 的
// research/e1-probe-verification.md。
func dshExtraManagedLines() string {
	return "    - id: specrune-panel\n      name: \"specrune-panel\"\n      config: {}\n"
}

// dshExtraNeutralFiles 返回中立目录里 fork 追加的文件（相对路径 → 内容）。
//
// 面板必须是完整 npm 包形态（package.json + lib/ 双半侧）：client-modules 从
// 挂载路径向上找最近 package.json 认包，缺一文件包就不成立，故整体落盘。
// 根 package.json 与 locale 是插件列表的标题/描述来源，与 plugin.js 同级。
func dshExtraNeutralFiles() map[string]string {
	files := map[string]string{
		"package.json": dshplatform.RootManifest(),
		// plugin.js 用相对导入引这两个模块，必须同目录落盘。
		"locate.js":       dshplatform.ModuleSource("locate.js"),
		"panel_follow.js": dshplatform.ModuleSource("panel_follow.js"),
	}
	for _, f := range dshplatform.LocaleFiles() {
		files["locale/"+f.Name] = f.Content
	}
	for _, f := range dshplatform.PanelFiles() {
		files["panel/"+f.Name] = f.Content
	}
	return files
}

// dshProfileName 把 DSH_PROFILE 的原始值归一成实际 profile 名：空白与非法值
// 都走默认，第二个返回值报告原始值是否合法。
//
// 合法性对齐 DSH 自己的 profileName（1–64 个字母数字下划线连字符、首字符须为
// 字母或数字、排除系统保留名）——非法名 DSH 会拒绝启动，这里不抛错是因为
// DshProfilePath 的签名不带 error，回退默认 + 体检告警比让路径拼成
// `profiles/a/b` 这种嵌套目录更可读。
//
// DshProfilePath 与体检的装配目标行共用这一处，默认值不再两处各写一遍。
func dshProfileName(env string) (string, bool) {
	p := strings.TrimSpace(env)
	if p == "" {
		return dshDefaultProfile, true
	}
	if !dshProfileNameValid(p) {
		// 返回值是「实际该用的名字」，调用方直接用不必再判：非法即落默认。
		return dshDefaultProfile, false
	}
	return p, true
}

// dshReservedProfiles 是 DSH 拒绝的 Windows 系统保留名（大小写不敏感）。
var dshReservedProfiles = map[string]struct{}{
	"node_modules": {}, "con": {}, "prn": {}, "aux": {}, "nul": {},
	"com1": {}, "com2": {}, "com3": {}, "com4": {}, "com5": {},
	"com6": {}, "com7": {}, "com8": {}, "com9": {},
	"lpt1": {}, "lpt2": {}, "lpt3": {}, "lpt4": {}, "lpt5": {},
	"lpt6": {}, "lpt7": {}, "lpt8": {}, "lpt9": {},
}

// dshProfileNameValid 按 DSH 的规则校验 profile 名。
func dshProfileNameValid(p string) bool {
	if len(p) < 1 || len(p) > 64 {
		return false
	}
	// 字符集全 ASCII，字节长度即字符长度；首字符必须是字母或数字。
	for i, r := range p {
		alnum := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if i == 0 && !alnum {
			return false
		}
		if !alnum && r != '_' && r != '-' {
			return false
		}
	}
	_, reserved := dshReservedProfiles[strings.ToLower(p)]
	return !reserved
}
