package dshplatform

// 本文件装 fork 追加的三类中立目录资产：根 package.json、locale 词条、panel 面板包。
//
// 与 embed.go 分文件声明是刻意的：embed.go 的 `//go:embed plugin.js agents/*.md`
// 是上游原文，fork 的新资源全部由这里的独立 embed 变量承载，上游那条指令
// 因此可以逐字不动（同步时 embed.go 零冲突）。

import (
	"embed"
	"io/fs"
	"sort"
	"strings"
)

//go:embed package.json locale/*.json panel locate.js panel_follow.js
var forkAssets embed.FS

// PanelDir 是 DSH 客户端插件包（任务看板面板）在中立目录内的落位。
// 双半侧：lib/index.js 宿主半侧（HTTP 路由 + subprocess 调 CLI）、
// lib/client.js 浏览器半侧（手写 __ModuleLoader__ bundle，零构建工具）；
// package.json 的 dsh.client 声明是 DSH 加载客户端 bundle 的契约入口。
const PanelDir = "panel"

// PanelFile 是面板包里的一个文件（Name 是相对 panel/ 的 POSIX 路径）。
type PanelFile struct {
	Name    string
	Content string
}

func readForkAsset(name string) string {
	raw, err := forkAssets.ReadFile(name)
	if err != nil {
		panic("dshplatform: 内嵌资产缺失 " + name + ": " + err.Error())
	}
	return string(raw)
}

// RootManifest 返回中立目录根的 package.json——plugin manager 据此显示
// 插件名与描述（裸文件直挂时列表里只剩 file:// 路径，2026-10-17 实录）。
func RootManifest() string { return readForkAsset("package.json") }

// LocaleFiles 返回宿主桥包的 locale 词条（相对 locale/ 的 POSIX 路径）。
// dsh-app-boot 的 readPluginMeta 用 locale/<lang>.json 的 meta.title/
// meta.description 做插件列表的本地化文案；缺失时回退包名。面板包的
// locale 随 panel/ 整体落盘，不经此函数。
func LocaleFiles() []PanelFile {
	var out []PanelFile
	err := fs.WalkDir(forkAssets, "locale", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		out = append(out, PanelFile{strings.TrimPrefix(p, "locale/"), readForkAsset(p)})
		return nil
	})
	if err != nil {
		panic("dshplatform: locale 资产目录缺失: " + err.Error())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ModuleSource 返回 plugin.js 依赖的 fork 自有模块源码（ESM 相对导入，必须与
// plugin.js 同目录落盘，否则中立目录形态下 import 直接失败）。
func ModuleSource(name string) string { return readForkAsset(name) }

// PanelFiles 返回面板包全部文件（相对 panel/ 的 POSIX 路径），按路径排序。
// client-modules 从挂载路径向上找最近 package.json 认包，故 panel/ 必须整体落盘。
func PanelFiles() []PanelFile {
	var out []PanelFile
	err := fs.WalkDir(forkAssets, PanelDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		// embed FS 路径恒为 POSIX，直接剥前缀即得相对路径（io/fs 无 Rel）。
		rel := strings.TrimPrefix(p, PanelDir+"/")
		out = append(out, PanelFile{rel, readForkAsset(p)})
		return nil
	})
	if err != nil {
		panic("dshplatform: panel 资产目录缺失: " + err.Error())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
