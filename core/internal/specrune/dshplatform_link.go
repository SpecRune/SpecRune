package specrune

// 本文件装 profile workspace 的本地 link 编排、市场实装互斥、装后体检挂点，
// 以及配套的小工具。
//
// 上游的 dshplatform_install.go 只留一行 dshLinkAndHealth(res) 调用；这整块
// 是 fork 的装配扩展，同步时不会与上游改动打架。

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// dshLinkAndHealth 在 profile 写好之后装本地 link 包并跑装后体检。
//
// insert 用裸包名后，DSH 需能在 profile 的 node_modules 里解析到包，所以必须
// 真的把它装进 workspace（pnpm link: 装 symlink，中立目录仍是唯一真源）。
//
// 市场实装互斥（10-30）：node_modules 里已有 npm 实装（实目录而非 symlink）时
// 跳过 link——覆盖会静默消灭 npm 依赖树（实录：init 重铺把 0.9.0-beta.4 实装
// 换成嵌入旧资产 0.1.0，注入桥退回旧代码 + PATH 旧 CLI，DSH 报 connector 运行
// 异常）。
func dshLinkAndHealth(res *PlatformInstallResult) {
	if dshMarketInstalled(filepath.Dir(DshProfilePath())) {
		res.Notes = append(res.Notes, "检测到市场实装（npm 安装的 specrune-dsh-host）：跳过 link 编排以免覆盖；要切回开发态，先在 profile 目录 pnpm remove specrune-dsh-host specrune-panel")
	} else if linkErr := dshLinkProfilePackages(); linkErr != nil {
		// 失败只提示不回滚：workspace 未装包时插件不激活（列表显示但打不开），
		// 重跑 init --dsh 或手动 pnpm add 即可收敛。
		res.Notes = append(res.Notes, "profile workspace 装包未完成: "+linkErr.Error())
	} else {
		res.Notes = append(res.Notes, "已装 profile 本地包（pnpm link）: specrune-dsh-host, specrune-panel")
	}
	dshPostInstallHealth(res)
}

// dshMarketInstalled 报告指定 profile 是否已有市场实装的 specrune-dsh-host
// （node_modules 里是实目录而非 link 编排的 symlink）。link 编排装的是
// symlink（lstat 可辨）；npm/pnpm 实装是真实目录。
//
// 收 profileDir 而不是内部读 DshProfilePath：体检拿到的也是 profileDir，
// 两处同一基准，调用方不必保证全局环境与参数一致。
func dshMarketInstalled(profileDir string) bool {
	p := filepath.Join(profileDir, "node_modules", "specrune-dsh-host")
	fi, err := os.Lstat(p)
	return err == nil && fi.IsDir() && fi.Mode()&os.ModeSymlink == 0
}

// dshLinkProfilePackages 在 profile workspace 目录用 pnpm 把中立目录的两个包
// 以 link: 协议装进 dependencies（symlink，中立目录为唯一真源）。
//
// 幂等：依赖已存在时 pnpm add 仅刷新 symlink，秒级完成。pnpm 不可用时报错
// 上浮为 Notes（DSH Desktop 自带 runtime pnpm；裸机需自装）。
func dshLinkProfilePackages() error {
	profileDir := filepath.Dir(DshProfilePath())
	specs := []string{
		"specrune-dsh-host@link:" + dshNeutralDir(),
		"specrune-panel@link:" + filepath.Join(dshNeutralDir(), "panel"),
	}
	pnpm, err := exec.LookPath("pnpm")
	if err != nil {
		return fmt.Errorf("pnpm 不在 PATH（%w）——请安装 pnpm 后重跑 init --dsh，或手动执行: cd %s && pnpm add %s", err, profileDir, strings.Join(specs, " "))
	}
	cmd := exec.Command(pnpm, append([]string{"add"}, specs...)...)
	cmd.Dir = profileDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("pnpm add 失败: %w\n%s", err, truncateForNote(string(out)))
	}
	return nil
}

// truncateForNote 把命令输出压到提示行能放下的一截（尾部保留——pnpm 的
// 错误摘要集中在末尾）。按 rune 截避免把多字节中文切成无效 UTF-8。
func truncateForNote(s string) string {
	if r := []rune(s); len(r) > 500 {
		return string(r[len(r)-500:])
	}
	return s
}
