package trellis

import (
	"slices"
	"strings"
)

// Platform 是一个宿主平台的注册接口。
//
// 加一个平台 = 实现本接口并 init() 自注册，不再改 trellis / cli 里的
// 平台 switch：安装（scaffold）、模板表（update / uninstall）、勾选框
// 与旗标（init）、展示（platforms）全部从 registry 派生。
type Platform interface {
	// ID 是内部平台标识（清单、受管路径、旗标 `--<ID>` 里用的那个）。
	ID() string
	// Desc 是 init 勾选框的描述行（Label 恒等于 ID）。
	Desc() string
	// DefaultOn 是 init 交互勾选框里的初始勾选状态。常用平台默认勾上；
	// 需要用户额外确认才生效的平台（如 Codex hooks 要先去 /hooks 审阅信任）
	// 默认不勾，避免一次回车就把它们全装进项目。
	DefaultOn() bool
	// DisplayName 是 `platforms` 命令给人看的名字。
	DisplayName() string
	// ConfigDir 是仓库内的平台配置目录（POSIX 相对路径，无尾斜杠）。
	ConfigDir() string
	// Install 把平台适配资产落到仓库里（scaffold 的平台循环调用）。
	Install(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error)
	// Templates 返回该平台的模板落位表（POSIX 相对路径 → 内容）。
	// 共享正文一源多落位的（如命令模板），各平台登记自己的落位。
	Templates() map[string]string
	// StructuredFileSpec 返回混合所有权文件的擦除器；nil 表示该平台
	// 没有结构化擦除条目。
	StructuredFileSpec() *StructuredFileSpec
}

// HomeManagedFile 描述一个落在**用户家目录**（仓库外）的受管文件。
//
// 家目录文件走不了清单 / 仓库相对路径的 StructuredFileSpec 通道（清单键是
// 仓库相对路径），由平台经 HomeManagedFileProvider 申报、卸载流程在仓库
// 清理后统一擦除（10-16 ScrubDshProfile 接线，design D3）。
type HomeManagedFile struct {
	// Path 是给人看的展示路径（`~/` 前缀形态）。
	Path string
	// AbsPath 是绝对路径（擦除落盘用）。
	AbsPath string
	// Reason 是给人看的擦除理由。
	Reason string
	// Scrub 是纯擦除函数（与 StructuredFileSpec.Scrub 同形：块外内容保留）。
	// WholeDir 条目不用它（目录没有「块外内容保留」语义），保持 nil。
	Scrub func(content string) ScrubResult
	// WholeDir 为真表示这是一个**整目录删除**条目：目录是本工具自己的领地
	// （如 dsh 的 ~/.dsh/specrune），卸载即整目录清场，不走内容擦除。
	WholeDir bool
}

// HomeManagedFileProvider 是 Platform 的**可选能力接口**：声明家目录受管
// 文件的平台实现它。刻意不加进 Platform 主接口——四平台里只有写仓库外的
// 平台（当前仅 dsh）需要它，主接口加必选方法等于三份空实现（对齐
// StructuredFileSpec 的 nil 语义）。分发点经 HomeManagedFiles() 问注册表，
// 不出现具体平台名（platform-registry.md §7 判据）。
type HomeManagedFileProvider interface {
	HomeManagedFiles() []HomeManagedFile
}

// HomeManagedFiles 收集全部平台申报的家目录受管文件（ID 字典序）。
func HomeManagedFiles() []HomeManagedFile {
	var out []HomeManagedFile
	for _, p := range platformRegistry {
		if hp, ok := p.(HomeManagedFileProvider); ok {
			out = append(out, hp.HomeManagedFiles()...)
		}
	}
	return out
}

// platformRegistry 是已注册的平台；恒按 ID 字典序维护。
//
// init() 在同包多个文件间的执行顺序是文件名序——让它决定勾选框 /
// 报错清单的展示顺序，等于把顺序寄托在文件名上（改个名顺序就变）。
// 注册即排序，顺序成为显式契约而不是隐式副产品。
var platformRegistry []Platform

// RegisterPlatform 注册一个平台。
//
// ID 撞号直接 panic：init 期撞号是编码错误，静默覆盖或双条目都会让
// 派生面（模板表 / 受管目录 / 旗标）悄悄分叉。
func RegisterPlatform(p Platform) {
	for _, q := range platformRegistry {
		if q.ID() == p.ID() {
			panic("platform registry: duplicate id " + p.ID())
		}
	}
	platformRegistry = append(platformRegistry, p)
	slices.SortFunc(platformRegistry, func(a, b Platform) int {
		return strings.Compare(a.ID(), b.ID())
	})
}

// Platforms 返回已注册平台（ID 字典序；克隆防调用方改注册表）。
func Platforms() []Platform { return slices.Clone(platformRegistry) }

// PlatformIDs 返回已注册平台的 ID 清单（注册序）。
func PlatformIDs() []string {
	ids := make([]string, 0, len(platformRegistry))
	for _, p := range platformRegistry {
		ids = append(ids, p.ID())
	}
	return ids
}

// platformByID 按内部 ID 查平台。
func platformByID(id string) (Platform, bool) {
	for _, p := range platformRegistry {
		if p.ID() == id {
			return p, true
		}
	}
	return nil, false
}

// supportedPlatformList 报「claude / codex / opencode / pi」形态的清单（报错文案用）。
func supportedPlatformList() string { return strings.Join(PlatformIDs(), " / ") }
