package cli

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"specrune/internal/specrune"
	"specrune/internal/tracker"
)

// DetectTrackerFromRemote 从 git remote URL 反推 external_tracker 的平台与坐标。
//
// 纯字符串解析：不读 .git/config、不发网络请求、不按目录猜仓库。认不出就返回
// false，调用方退回交互问答——认错平台时用户看不见（只多一行来源提示），所以
// 宁可多问一次也不猜。支持三种形态：
//
//	git@github.com:o/r.git              scp 形态
//	ssh://git@host:2222/o/r.git        SSH URL 形态
//	https://user:pw@host/o/r.git/      HTTPS 形态（userinfo / 端口 / 末尾斜杠 / .git 均可）
func DetectTrackerFromRemote(rawURL string) (tracker.Config, bool) {
	host, path, ok := splitRemoteURL(rawURL)
	if !ok {
		return tracker.Config{}, false
	}
	segs := strings.Split(path, "/")
	if len(segs) < 2 {
		return tracker.Config{}, false
	}

	switch {
	case host == "github.com":
		return remoteTrackerConfig("github", segs[0], segs[1], "")

	case host == "gitlab.com":
		// GitLab 的 owner 是完整 group 路径（g/sub），project 才是末段。
		return remoteTrackerConfig("gitlab", strings.Join(segs[:len(segs)-1], "/"), segs[len(segs)-1], "")

	case host == "dev.azure.com":
		// 路径固定 org/project/_git/repo：project 是第 2 段，仓库名（第 4 段）
		// 不进配置——tracker.Config.Project 要的是 Azure project，不是 repo。
		if len(segs) < 4 || segs[2] != "_git" {
			return tracker.Config{}, false
		}
		return remoteTrackerConfig("azure-devops", segs[0], segs[1], "")

	case host == "ssh.dev.azure.com", host == "vs-ssh.visualstudio.com":
		// SSH 形态把 org/project/repo 挂在 v3 后面，没有 _git 段。旧域名
		// `vs-ssh.visualstudio.com` 与 `ssh.dev.azure.com` 路径形状一致。
		if len(segs) < 4 || segs[0] != "v3" {
			return tracker.Config{}, false
		}
		return remoteTrackerConfig("azure-devops", segs[1], segs[2], "")

	case strings.HasSuffix(host, ".visualstudio.com"):
		// 老域名把 organization 放在 host 首段：o.visualstudio.com/p/_git/r。
		// `org.visualstudio.com/DefaultCollection/p/_git/r`（无 _git 前导）也归这里：
		// project 取 `_git` 前一段，DefaultCollection 是集合而不是 project。
		org, _, _ := strings.Cut(host, ".")
		if idx := slices.Index(segs, "_git"); idx >= 1 && idx+1 < len(segs) {
			return remoteTrackerConfig("azure-devops", org, segs[idx-1], "https://"+host)
		}
		if len(segs) < 3 || segs[1] != "_git" {
			return tracker.Config{}, false
		}
		return remoteTrackerConfig("azure-devops", org, segs[0], "https://"+host)

	case strings.Contains(host, "github") && strings.Contains(host, "gitlab"):
		// 两个品牌名同时出现（`github-gitlab.corp.example`）：猜哪个都可能错，而错
		// 平台的 base_url 会让客户端把请求打到错地方。宁可去问人。
		return tracker.Config{}, false

	case strings.Contains(host, "github"):
		// 自托管 GitHub Enterprise：API 在 /api/v3 而不是 host 根。
		return remoteTrackerConfig("github", segs[0], segs[1], "https://"+host+"/api/v3")

	case strings.Contains(host, "gitlab"):
		return remoteTrackerConfig("gitlab", strings.Join(segs[:len(segs)-1], "/"), segs[len(segs)-1], "https://"+host)
	}
	return tracker.Config{}, false
}

// splitRemoteURL 把 remote URL 归一化成 host + 仓库路径（去掉 .git、末尾斜杠、
// userinfo 与端口）。没有 host 的形态（file:// 与本地绝对路径）返回 false——
// 那不是任何平台的坐标。
func splitRemoteURL(raw string) (host, path string, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", false
	}
	if i := strings.Index(raw, "://"); i >= 0 {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return "", "", false
		}
		host, path = u.Hostname(), u.Path
	} else {
		// scp 形态 [user@]host:path。没有 @ 也成立（`host:path`），冒号是唯一
		// 分隔符；盘符形态会被判成 host=C 这种单字母，下面按平台查不到即退化。
		if at := strings.LastIndex(raw, "@"); at >= 0 {
			raw = raw[at+1:]
		}
		hostPart, pathPart, found := strings.Cut(raw, ":")
		if !found {
			return "", "", false
		}
		host, path = hostPart, pathPart
	}
	host = strings.ToLower(strings.TrimSpace(host))
	// `www.` 只是网站入口，不是 API 入口：`www.github.com` 归一成 github.com，否则
	// 会被当成自托管实例并写出一个不存在的 `https://www.github.com/api/v3`。
	host = strings.TrimPrefix(host, "www.")
	path = strings.Trim(strings.TrimSuffix(strings.Trim(path, "/"), ".git"), "/")
	if host == "" || path == "" {
		return "", "", false
	}
	return host, path, true
}

// remoteTrackerConfig 组装探测结果。Owner/Project 任一为空说明路径段数不对，
// 宁可返回 false 让调用方去问——空字段拼出来的配置过不了 Validate。
func remoteTrackerConfig(typ, owner, project, baseURL string) (tracker.Config, bool) {
	if owner == "" || project == "" {
		return tracker.Config{}, false
	}
	return tracker.Config{
		Mode:     tracker.ModeOnline,
		Type:     typ,
		Owner:    owner,
		Project:  project,
		TokenEnv: tracker.DefaultTokenEnv(typ),
		BaseURL:  baseURL,
	}, true
}

// probeTrackerRemote 读本仓库的 remote 并解析成追踪配置。
//
// 返回的 source 形如 `git-remote:origin`，用于提示语与 --json：探测静默生效，
// 用户只能靠这行知道坐标是哪儿来的。任何一步失败都只是「没探测到」——非 git
// 目录、没有 remote、认不出的 host 走同一条退化路径，不新增错误。
func probeTrackerRemote(root string) (cfg tracker.Config, source string, ok bool) {
	name, err := specrune.DefaultRemoteName(root)
	if err != nil {
		return tracker.Config{}, "", false
	}
	// 读 .git/config 里的原值，不读 `git remote get-url`：后者会应用
	// `url.<base>.insteadOf`，公司镜像/网关会把坐标改成本机地址。
	raw, err := specrune.GitRemoteURL(root, name)
	if err != nil {
		return tracker.Config{}, "", false
	}
	cfg, ok = DetectTrackerFromRemote(raw)
	if !ok {
		return tracker.Config{}, "", false
	}
	return cfg, "git-remote:" + name, true
}

// trackerRemoteRewriteNote 用一行话说明「remote 被 insteadOf 改写过」。
//
// 改写本身对 git 是正常的（公司镜像、网关常见），但它把「仓库在哪个平台」与
// 「本机凭据该发给谁」都搅混了。探测与宿主闸现在都读原值，这句提示是给用户的
// 解释：报错里的主机名可能是哪个、为什么不再报错。无改写时返回 ""。
func trackerRemoteRewriteNote(root string) string {
	name, err := specrune.DefaultRemoteName(root)
	if err != nil {
		return ""
	}
	canonical, err := specrune.GitRemoteURL(root, name)
	if err != nil {
		return ""
	}
	rewritten, err := specrune.RewrittenGitRemoteURL(root, name)
	if err != nil || rewritten == "" || rewritten == canonical {
		return ""
	}
	return fmt.Sprintf("%s 的 URL 被 git 的 url.*.insteadOf 改写为 %s；追踪坐标与凭据 host 都读原值 %s",
		name, redactURLUserinfo(rewritten), redactURLUserinfo(canonical))
}
