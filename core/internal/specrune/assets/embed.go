// Package assets 存放 CLI 唯一拥有的跨宿主资产：技能正文。
//
// 技能平台无关，`init` 只落共享根 `.agents/skills/` 一份；Pi / OpenCode /
// Codex 按各自发现路径读它。命令模板与各宿主 agent 定义随插件包走
// （`plugins/<host>/`），不再嵌进二进制——CLI 没有东西可安装它们，留一份
// 副本只会成为第三个真相。
package assets

import (
	"embed"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed skills/**
var assets embed.FS

// SkillFile 是一个技能内的单个文件，路径相对技能根目录。
type SkillFile struct {
	// Name 是技能名（目录名），例如 `specrune-meta`。
	Name string
	// Rel 是技能内的相对路径，例如 `SKILL.md` 或 `references/forum.md`。
	Rel string
	// Content 是文件正文。
	Content string
}

// Skills 返回全部技能文件，按 (技能名, 相对路径) 排序。
//
// `**` 在 embed 里匹配任意层目录，所以这里用 fs.WalkDir 而不是 ReadDir，
// 否则技能会落成一个只有 SKILL.md 的空壳，索引里指向的 references/*.md
// 全部 404。
func Skills() []SkillFile {
	var out []SkillFile
	_ = fs.WalkDir(assets, "skills", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		parts := strings.Split(filepath.ToSlash(p), "/")
		if len(parts) < 3 {
			return nil
		}
		out = append(out, SkillFile{
			Name:    parts[1],
			Rel:     strings.Join(parts[2:], "/"),
			Content: readAsset(filepath.ToSlash(p)),
		})
		return nil
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Rel < out[j].Rel
	})
	return out
}

func readAsset(name string) string {
	b, err := assets.ReadFile(name)
	if err != nil {
		// 资产是编译期嵌进来的，读不到只可能是 embed 指令写错了。
		// 静默返回空串会让 init 落下一堆空文件，比直接 panic 难查得多。
		panic("assets: 内嵌资产缺失 " + name + ": " + err.Error())
	}
	return string(b)
}
