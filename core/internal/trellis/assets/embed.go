// Package assets 存放两个平台共享的 AI 资产内容（skills 与 commands）。
//
// 这两类正文对 Pi 与 OpenCode 是同一份：宿主读的是 SKILL.md / prompt 模板
// 本身，路径与命名规则由各平台的安装器决定。内容因此只嵌在这里一处——
// 两份副本（piplatform/skills 与 ocplatform/skills）随时间漂移是必然的，
// 而漂移的症状是「一个平台行为悄悄变了、另一个没有」，极难发现。
//
// 平台专属的资产不进来：agents 的 frontmatter 两平台 schema 不同、
// settings.json / 插件只有单边使用，它们留在 piplatform / ocplatform。
package assets

import (
	"embed"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed commands/*.md skills/**
var assets embed.FS

// CommandFile 是一条命令模板。
type CommandFile struct {
	// Name 是命令基名（不含 .md），例如 `start`。
	//
	// 最终文件名由各平台拼装：Pi 落 `.pi/prompts/specrune-<name>.md`
	// （命令名 `/specrune-<name>`），OpenCode 落
	// `.opencode/commands/specrune/<name>.md`（命令名 `/specrune/<name>`）。
	Name string
	// Content 是模板正文。
	Content string
}

// Commands 返回全部命令模板，按名排序。
//
// 排序让 init / update 的输出稳定：一个每次跑都给出不同顺序的清单，
// 会让「这次到底改了什么」没法用 diff 看。
func Commands() []CommandFile {
	entries, err := fs.ReadDir(assets, "commands")
	if err != nil {
		return nil
	}
	out := make([]CommandFile, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		out = append(out, CommandFile{
			Name:    strings.TrimSuffix(e.Name(), ".md"),
			Content: readAsset("commands/" + e.Name()),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// SkillFile 是一个技能内的单个文件，路径相对技能根目录。
type SkillFile struct {
	// Name 是技能名（目录名），例如 `specrune-channel`。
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
