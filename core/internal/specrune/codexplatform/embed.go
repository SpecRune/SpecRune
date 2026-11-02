// Package codexplatform stores the project-local assets loaded by Codex.
package codexplatform

import (
	"embed"
	"io/fs"
	"sort"
	"strings"
)

//go:embed hooks.json agents/*.toml
var assets embed.FS

const (
	PlatformDir = ".codex"
	HooksPath   = PlatformDir + "/hooks.json"
	AgentDir    = PlatformDir + "/agents"
)

func HooksJSON() string { return readAsset("hooks.json") }

type AgentFile struct {
	Name    string
	Content string
}

func Agents() []AgentFile {
	entries, err := fs.ReadDir(assets, "agents")
	if err != nil {
		panic("codexplatform: agents 资产目录缺失: " + err.Error())
	}
	out := make([]AgentFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".toml") {
			continue
		}
		out = append(out, AgentFile{entry.Name(), readAsset("agents/" + entry.Name())})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func readAsset(name string) string {
	raw, err := assets.ReadFile(name)
	if err != nil {
		panic("codexplatform: 内嵌资产缺失 " + name + ": " + err.Error())
	}
	return string(raw)
}
