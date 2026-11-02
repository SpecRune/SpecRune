package specrune

import (
	"slices"
	"strings"
)

// Platform 是一个宿主平台的注册接口。
//
// 加一个平台 = 实现本接口并 init() 自注册，不再改 specrune / cli 里的平台 switch：安装
// （scaffold）、模板表（update / uninstall）、勾选框与旗标（init）、展示（platforms）全部
// 从 registry 派生。
type Platform interface {
	// ID 是内部平台标识（清单、受管路径、旗标 `--<ID>` 里用的那个）。
	ID() string
	// Desc 是 init 勾选框的描述行（Label 恒等于 ID）。
	Desc() string
	// DefaultOn 是 init 交互勾选框里的初始勾选状态。常用平台默认勾上；需要用户额外确认
	// 才生效的平台（如 Codex hooks 要先去 /hooks 审阅信任）默认不勾，避免一次回车就把它们
	// 全装进项目。
	DefaultOn() bool
	// DisplayName 是 `platforms` 命令给人看的名字。
	DisplayName() string
	// ConfigDir 是仓库内的平台配置目录（POSIX 相对路径，无尾斜杠）。
	ConfigDir() string
	// Install 把平台适配资产落到仓库里（scaffold 的平台循环调用）。
	Install(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error)
	// Templates 返回该平台的模板落位表（POSIX 相对路径 → 内容）。共享正文一源多落位的
	// （如命令模板），各平台登记自己的落位。
	Templates() map[string]string
	// StructuredFileSpec 返回混合所有权文件的擦除器；nil 表示该平台没有结构化擦除条目。
	StructuredFileSpec() *StructuredFileSpec
}

// HomeManagedFile 描述一个落在用户家目录（仓库外）的受管文件。
//
// 家目录文件走不了清单 / 仓库相对路径的 StructuredFileSpec 通道（清单键是仓库相对路径），
// 由平台经 HomeManagedFileProvider 申报、卸载流程在仓库清理后统一擦除。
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
	// WholeDir 为真表示这是一个整目录删除条目：目录是本工具自己的领地（如 dsh 的
	// ~/.dsh/specrune），卸载即整目录清场，不走内容擦除。
	WholeDir bool
}

// HomeManagedFileProvider 是 Platform 的可选能力接口：声明家目录受管文件的平台实现它。
// 刻意不加进 Platform 主接口——只有写仓库外的平台（当前仅 dsh）需要它，主接口加必选方法
// 等于三份空实现（对齐 StructuredFileSpec 的 nil 语义）。
type HomeManagedFileProvider interface {
	HomeManagedFiles() []HomeManagedFile
}

// InstalledMarker 是 Platform 的可选能力接口：在平台的配置目录里找到「只有本工具
// 会写」的痕迹，才判定本工具装过它。
//
// 为什么不用「ConfigDir 存在」：配置目录是宿主自己与其它工具都会创建的，
// 目录存在只说明「有人用过这个宿主」，不说明「本工具装过」。拿目录当证据会让
// update 在别人的目录里凭空落资产（并顺手建出目录与配置文件）。
//
// 不实现的平台（当前仅 dsh）只认清单——dsh 的项目足迹为零，`.dsh/` 是中立化之前的
// 历史落位，迁移摘键后目录往往还在，拿它当证据会把已迁走的文件重新认领回项目
// （req:backend/storage-guidelines#platform-detection）。
//
// 刻意不做成主接口方法：不认这条判据的平台本来就少，加进主接口等于给每个 adapter
// 一份 false 样板。
type InstalledMarker interface {
	// InstalledByMarker 是纯只读探测：目录缺失、文件读不到、JSON 非法一律返回
	// false，不返回 error——装配判定不该因为一个坏文件让整个 update 失败。
	InstalledByMarker(cwd string) bool
}

// installedByMarker 查询平台的痕迹判据；未实现该能力的平台返回 false（只认清单）。
func installedByMarker(p Platform, cwd string) bool {
	m, ok := p.(InstalledMarker)
	return ok && m.InstalledByMarker(cwd)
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
// init() 在同包多个文件间的执行顺序是文件名序——让它决定勾选框 / 报错清单的展示顺序，等于
// 把顺序寄托在文件名上。注册即排序，顺序成为显式契约。
var platformRegistry []Platform

// RegisterPlatform 注册一个平台。
//
// ID 撞号直接 panic：init 期撞号是编码错误，静默覆盖或双条目都会让派生面（模板表 /
// 受管目录 / 旗标）悄悄分叉。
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
