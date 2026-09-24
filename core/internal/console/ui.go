package console

// pageHTML 是控制台的单页应用。
//
// 单文件、零依赖，理由是可维护性：这个页面要能在一个没有 npm 的机器上
// 被打开、被审查、被修改。构建链是「看板」这类工具最不需要的东西。
//
// 主题跟随系统（prefers-color-scheme），因为控制台几乎总是和 IDE 并排
// 开着——一个和周围环境反色的面板，看十分钟就开始刺眼。
const pageHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>SpecRune 控制台</title>
<style>
  :root {
    color-scheme: light dark;
    --bg: #ffffff;
    --bg-soft: #f6f7f9;
    --bg-sunken: #eceef2;
    --fg: #1c1f23;
    --fg-soft: #5b636e;
    --fg-faint: #8b939e;
    --border: #dfe3e8;
    --border-strong: #c6ccd4;
    --accent: #2f6feb;
    --accent-soft: #e8f0fe;
    --ok: #1a7f4b;
    --ok-soft: #e6f4ec;
    --warn: #9a6700;
    --warn-soft: #fdf3e0;
    --danger: #c0392b;
    --danger-soft: #fdecea;
    --mono: ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, "Liberation Mono", monospace;
  }
  @media (prefers-color-scheme: dark) {
    :root {
      --bg: #16181d;
      --bg-soft: #1c1f25;
      --bg-sunken: #23272e;
      --fg: #e6e8ec;
      --fg-soft: #a3abb6;
      --fg-faint: #6f7885;
      --border: #2c313a;
      --border-strong: #3d434e;
      --accent: #6ba1ff;
      --accent-soft: #1e2a40;
      --ok: #56c596;
      --ok-soft: #16301f;
      --warn: #e0b341;
      --warn-soft: #33280f;
      --danger: #ef7a6d;
      --danger-soft: #331b19;
    }
  }
  * { box-sizing: border-box; }
  html, body { margin: 0; padding: 0; }
  body {
    background: var(--bg);
    color: var(--fg);
    font: 14px/1.6 -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC",
          "Hiragino Sans GB", "Microsoft YaHei", sans-serif;
    -webkit-font-smoothing: antialiased;
  }
  code, .mono { font-family: var(--mono); font-size: 12.5px; }
  a { color: var(--accent); text-decoration: none; }
  a:hover { text-decoration: underline; }

  header {
    display: flex; align-items: center; gap: 14px;
    padding: 14px 22px;
    border-bottom: 1px solid var(--border);
    background: var(--bg-soft);
    position: sticky; top: 0; z-index: 20;
    flex-wrap: wrap;
  }
  header h1 { font-size: 15px; font-weight: 600; margin: 0; letter-spacing: .2px; }
  header .ver { color: var(--fg-faint); font-family: var(--mono); font-size: 12px; }
  header .spacer { flex: 1; }
  .dot { width: 8px; height: 8px; border-radius: 50%; display: inline-block; margin-right: 6px; }
  .dot.on { background: var(--ok); box-shadow: 0 0 0 3px var(--ok-soft); }
  .dot.off { background: var(--fg-faint); box-shadow: 0 0 0 3px var(--bg-sunken); }
  .dot.warn { background: var(--warn); box-shadow: 0 0 0 3px var(--warn-soft); }
  .muted { color: var(--fg-soft); font-size: 13px; }

  main { padding: 22px; max-width: 1500px; margin: 0 auto; }
  .grid { display: grid; gap: 16px; }
  .cards { grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); }
  .cols { grid-template-columns: minmax(0, 300px) minmax(0, 1fr); align-items: start; }
  @media (max-width: 900px) { .cols { grid-template-columns: 1fr; } }

  .card {
    background: var(--bg-soft);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 14px 16px;
  }
  .card .k { color: var(--fg-soft); font-size: 12px; text-transform: uppercase; letter-spacing: .6px; }
  .card .v { font-size: 26px; font-weight: 600; font-variant-numeric: tabular-nums; margin-top: 4px; }
  .card .sub { color: var(--fg-faint); font-size: 12px; margin-top: 2px; }

  h2 { font-size: 13px; text-transform: uppercase; letter-spacing: .7px;
       color: var(--fg-soft); margin: 24px 0 10px; font-weight: 600; }
  h2:first-child { margin-top: 0; }

  .panel { background: var(--bg-soft); border: 1px solid var(--border); border-radius: 10px; overflow: hidden; }
  .panel + .panel { margin-top: 14px; }

  table { width: 100%; border-collapse: collapse; }
  th, td { text-align: left; padding: 9px 14px; border-bottom: 1px solid var(--border); vertical-align: top; }
  th { font-size: 12px; color: var(--fg-soft); font-weight: 600; background: var(--bg-sunken);
       position: sticky; top: 0; }
  tbody tr:last-child td { border-bottom: none; }
  tbody tr.is-active { background: var(--accent-soft); }
  tbody tr:hover { background: var(--bg-sunken); }

  .pill {
    display: inline-block; padding: 2px 8px; border-radius: 999px;
    font-size: 11.5px; font-weight: 600; white-space: nowrap;
    border: 1px solid transparent;
  }
  .pill.planning   { background: var(--warn-soft);   color: var(--warn);   border-color: currentColor; }
  .pill.in_progress{ background: var(--accent-soft); color: var(--accent); border-color: currentColor; }
  .pill.completed,
  .pill.done       { background: var(--ok-soft);     color: var(--ok);     border-color: currentColor; }
  .pill.active     { background: var(--accent-soft); color: var(--accent); border-color: currentColor; }
  .pill.unknown    { background: var(--bg-sunken);   color: var(--fg-faint); border-color: var(--border-strong); }

  .tag { display: inline-block; padding: 1px 6px; border-radius: 4px; font-size: 11.5px;
         background: var(--bg-sunken); color: var(--fg-soft); border: 1px solid var(--border); }
  .tag.empty { background: var(--danger-soft); color: var(--danger); border-color: currentColor; }
  .tag.ok { background: var(--ok-soft); color: var(--ok); border-color: currentColor; }

  .bar { height: 5px; border-radius: 3px; background: var(--bg-sunken); overflow: hidden; min-width: 70px; }
  .bar > i { display: block; height: 100%; background: var(--ok); }

  ul.repos { list-style: none; margin: 0; padding: 0; }
  ul.repos li { padding: 10px 12px; border-radius: 8px; cursor: pointer; margin-bottom: 4px;
                border: 1px solid transparent; }
  ul.repos li:hover { background: var(--bg-soft); }
  ul.repos li.sel { background: var(--accent-soft); border-color: var(--accent); }
  ul.repos li .p { font-family: var(--mono); font-size: 12px; word-break: break-all; }

  pre {
    margin: 0; padding: 14px; background: var(--bg-sunken);
    border-top: 1px solid var(--border);
    max-height: 480px; overflow: auto;
    font-family: var(--mono); font-size: 12.5px; line-height: 1.55;
    white-space: pre-wrap; word-break: break-word;
  }
  .snap-head { display: flex; align-items: center; gap: 10px; padding: 9px 14px; cursor: pointer; }
  .snap-head:hover { background: var(--bg-sunken); }
  .snap-head .id { font-family: var(--mono); font-size: 12px; }
  .snap-head .spacer { flex: 1; }
  .hidden { display: none; }
  .warnbox { background: var(--warn-soft); border: 1px solid var(--warn); color: var(--fg);
             padding: 10px 14px; border-radius: 8px; font-size: 13px; margin-bottom: 14px; }
  .errbox  { background: var(--danger-soft); border: 1px solid var(--danger); color: var(--fg);
             padding: 10px 14px; border-radius: 8px; font-size: 13px; margin-bottom: 14px; }
  .empty { padding: 22px 14px; color: var(--fg-faint); text-align: center; font-size: 13px; }
  .row { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
  .kv { display: grid; grid-template-columns: auto 1fr; gap: 3px 12px; font-size: 13px; }
  .kv dt { color: var(--fg-soft); }
  .kv dd { margin: 0; font-family: var(--mono); font-size: 12.5px; word-break: break-all; }
  button {
    font: inherit; font-size: 12.5px; padding: 4px 11px; border-radius: 6px;
    border: 1px solid var(--border-strong); background: var(--bg); color: var(--fg);
    cursor: pointer;
  }
  button:hover { background: var(--bg-sunken); }
  button.on { border-color: var(--accent); color: var(--accent); background: var(--accent-soft); }
</style>
</head>
<body>
<header>
  <h1>SpecRune 控制台</h1>
  <span class="ver">{{VERSION}}</span>
  <span class="spacer"></span>
  <span class="muted"><span id="dstatus" class="dot off"></span><span id="dtext">连接中…</span></span>
  <button id="autobtn" class="on" title="由服务端推送触发刷新">实时刷新: 开</button>
  <button id="refresh">刷新</button>
</header>

<main>
  <div id="alerts"></div>

  <div class="grid cards" id="stats"></div>

  <h2>仓库</h2>
  <div class="grid cols">
    <div class="panel"><ul class="repos" id="repos"></ul></div>
    <div id="repodetail"><div class="empty">选择一个仓库查看详情</div></div>
  </div>

  <h2>注入快照</h2>
  <div class="panel" id="snapshots"><div class="empty">—</div></div>

  <h2>会话指针</h2>
  <div class="panel" id="sessions"><div class="empty">—</div></div>

  <h2>子代理</h2>
  <div class="panel" id="subagents"><div class="empty">—</div></div>
</main>

<script>
(function () {
  "use strict";

  var state = { snap: null, root: null, tasks: null, specs: null, live: true, openSnap: {} };

  function el(id) { return document.getElementById(id); }
  function esc(s) {
    return String(s == null ? "" : s)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  }
  function pill(status) {
    var s = String(status || "unknown");
    return '<span class="pill ' + esc(s) + '">' + esc(s) + "</span>";
  }
  function bytes(n) {
    n = Number(n) || 0;
    if (n < 1024) return n + " B";
    if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
    return (n / 1048576).toFixed(2) + " MB";
  }
  function ago(iso) {
    if (!iso) return "—";
    var t = Date.parse(iso);
    if (isNaN(t)) return iso;
    var d = Math.floor((Date.now() - t) / 1000);
    if (d < 60) return d + " 秒前";
    if (d < 3600) return Math.floor(d / 60) + " 分钟前";
    if (d < 86400) return Math.floor(d / 3600) + " 小时前";
    return Math.floor(d / 86400) + " 天前";
  }
  function get(url) {
    return fetch(url, { headers: { Accept: "application/json" } }).then(function (r) {
      return r.json().then(function (j) {
        if (!r.ok) throw new Error(j && j.error ? j.error : ("HTTP " + r.status));
        return j;
      });
    });
  }
  var q = encodeURIComponent;

  // ---------------------------------------------------------------- 概览

  function renderStats() {
    var s = state.snap || {};
    var repos = s.repos || [];
    var activeCount = 0, taskCount = 0;
    repos.forEach(function (r) { taskCount += r.taskCount || 0; if (r.activeTask) activeCount++; });
    var snaps = s.snapshots || [];
    var cards = [
      { k: "仓库", v: repos.length, sub: repos.filter(function (r) { return r.missing; }).length + " 个路径失效" },
      { k: "活跃任务", v: activeCount, sub: "共 " + taskCount + " 个未归档任务" },
      { k: "注入快照", v: snaps.length, sub: "当前仓库保留量" },
      { k: "子代理", v: (s.daemon && s.daemon.subagents ? s.daemon.subagents.length : 0), sub: "已记录的运行实例" }
    ];
    el("stats").innerHTML = cards.map(function (c) {
      return '<div class="card"><div class="k">' + esc(c.k) + '</div><div class="v">' +
        esc(c.v) + '</div><div class="sub">' + esc(c.sub) + "</div></div>";
    }).join("");

    var alerts = [];
    if (s.error) alerts.push('<div class="warnbox">' + esc(s.error) + "</div>");
    var unstable = snaps.filter(function (x) { return x.stable === false; });
    if (unstable.length > 0) {
      alerts.push('<div class="warnbox">最近 <b>' + unstable.length +
        "</b> 次注入块的字节内容发生了变化——systemPrompt 前缀缓存会从变化处失效。" +
        "展开快照可以看到具体差异。</div>");
    }
    el("alerts").innerHTML = alerts.join("");

    var up = s.daemonUp;
    el("dstatus").className = "dot " + (up ? "on" : "off");
    el("dtext").textContent = up
      ? ("守护进程 pid " + s.daemon.pid + " · 已运行 " + Math.round(s.daemon.uptimeSeconds) + " 秒" +
         (s.daemon.watcherActive ? " · 文件监听已启用" : " · 文件监听不可用") +
         // 访问令牌降级是安全事件：正常实例不该出现这句话（规格 §3.4）。
         (s.daemon.tokenEnforced === false ? " · ⚠ 令牌未启用（无鉴权模式）" : ""))
      : "守护进程未运行（磁盘直读）";
  }

  // ---------------------------------------------------------------- 仓库

  function renderRepos() {
    var repos = (state.snap && state.snap.repos) || [];
    if (repos.length === 0) {
      el("repos").innerHTML = '<div class="empty">没有已注册的仓库</div>';
      return;
    }
    if (!state.root) state.root = repos[0].root;
    el("repos").innerHTML = repos.map(function (r) {
      var sel = r.root === state.root ? " class=sel" : "";
      var name = r.alias || r.root;
      return '<li data-root="' + esc(r.root) + '"' + sel + '">' +
        '<div class="p">' + esc(name) + "</div>" +
        '<div class="muted">' + (r.missing ? "路径不存在" :
          ((r.taskCount || 0) + " 任务 · " + (r.specCount || 0) + " 规范 · @" + esc(r.developer || "?"))) +
        "</div></li>";
    }).join("");
    Array.prototype.forEach.call(el("repos").querySelectorAll("li"), function (li) {
      li.addEventListener("click", function () {
        state.root = li.getAttribute("data-root");
        loadRepo();
      });
    });
    renderRepoDetail();
  }

  function currentRepo() {
    var repos = (state.snap && state.snap.repos) || [];
    for (var i = 0; i < repos.length; i++) if (repos[i].root === state.root) return repos[i];
    return null;
  }

  function renderRepoDetail() {
    var r = currentRepo();
    if (!r) { el("repodetail").innerHTML = '<div class="empty">选择一个仓库查看详情</div>'; return; }
    var t = state.tasks;
    var html = "";

    if (r.activeTask) {
      html += '<div class="panel"><div style="padding:14px 16px">' +
        '<div class="row"><b style="font-size:15px">' + esc(r.activeTaskName || r.activeTask) + "</b>" +
        pill(r.activeStatus) + '<span class="muted">当前活跃任务</span></div>' +
        '<dl class="kv" style="margin-top:10px">' +
        "<dt>引用</dt><dd>" + esc(r.activeTask) + "</dd>" +
        "<dt>开发者</dt><dd>" + esc(r.developer || "—") + "</dd>" +
        "<dt>最近活动</dt><dd>" + esc(ago(r.lastActive)) + "</dd>" +
        "</dl></div></div>";
    } else {
      html += '<div class="warnbox">该仓库没有活跃任务。' +
        "没有会话指针时 <code>specrune inject</code> 只能注入 <code>no_task</code> 状态。</div>";
    }

    var tasks = (t && t.tasks) || [];
    if (tasks.length === 0) {
      html += '<div class="panel"><div class="empty">没有未归档的任务</div></div>';
    } else {
      html += '<div class="panel"><table><thead><tr>' +
        "<th>目录</th><th>状态</th><th>标题</th><th>产物</th><th>上下文</th><th>负责人</th>" +
        "</tr></thead><tbody>";
      tasks.forEach(function (x) {
        html += '<tr class="' + (x.active ? "is-active" : "") + '">' +
          '<td class="mono">' + (x.active ? "→ " : "") + esc(x.dir) + "</td>" +
          "<td>" + pill(x.status) + "</td>" +
          "<td>" + esc(x.title) + (x.children && x.children.length
            ? '<div class="muted">子任务 ' + x.childDone + "/" + x.children.length + "</div>" : "") + "</td>" +
          '<td class="mono">' +
            (x.hasPrd ? "prd " : "") + (x.hasDesign ? "design " : "") + (x.hasImplement ? "impl" : "") +
            (!x.hasPrd && !x.hasDesign && !x.hasImplement ? "—" : "") + "</td>" +
          '<td>' + (x.contextCount > 0
            ? '<span class="tag ok">' + x.contextCount + " 条</span>"
            : '<span class="tag empty">0 条</span>') + "</td>" +
          "<td>" + esc(x.assignee || "—") + "</td></tr>";
      });
      html += "</tbody></table></div>";
    }

    var archived = (t && t.archive) || [];
    if (archived.length > 0) {
      html += '<div class="panel"><div style="padding:10px 16px" class="muted">已归档 ' +
        archived.length + " 个</div></div>";
    }

    var specs = state.specs || [];
    if (specs.length > 0) {
      html += '<div class="panel"><div style="padding:10px 16px" class="muted">规范文件 ' +
        specs.length + " 个</div><table><tbody>";
      specs.slice(0, 40).forEach(function (sp) {
        html += '<tr><td class="mono">' + esc(sp.path) + "</td><td>" + esc(sp.title || "") +
          '</td><td class="muted">' + bytes(sp.bytes) + "</td></tr>";
      });
      html += "</tbody></table></div>";
    }

    el("repodetail").innerHTML = html;
  }

  function loadRepo() {
    if (!state.root) return;
    Promise.all([
      get("/api/tasks?root=" + q(state.root)).catch(function () { return { tasks: [], archive: [] }; }),
      get("/api/specs?root=" + q(state.root)).catch(function () { return { specs: [] }; })
    ]).then(function (res) {
      state.tasks = res[0];
      state.specs = res[1].specs || [];
      renderRepos();
    });
  }

  // ---------------------------------------------------------------- 快照

  function renderSnapshots() {
    var snaps = (state.snap && state.snap.snapshots) || [];
    if (snaps.length === 0) {
      el("snapshots").innerHTML = '<div class="empty">还没有注入快照。' +
        "运行 <code>specrune task start &lt;任务&gt;</code> 或让子代理派发一次即可生成。</div>";
      return;
    }
    var html = "";
    snaps.slice(0, 30).forEach(function (s, i) {
      var open = state.openSnap[s.id];
      html += '<div class="panel" style="margin-bottom:8px">' +
        '<div class="snap-head" data-id="' + esc(s.id) + '">' +
        '<span class="id">' + esc(s.id) + "</span>" +
        '<span class="tag">' + esc(s.agent || "?") + "</span>" +
        (s.taskRef ? '<span class="mono muted">' + esc(s.taskRef) + "</span>" : "") +
        '<span class="spacer"></span>' +
        (s.stable ? '<span class="tag ok">字节稳定</span>'
                  : '<span class="tag empty">已变化</span>') +
        '<span class="muted">' + bytes(s.bytes) + ' · ' + s.entryCount + " 项 · 裁掉 " +
        s.droppedCount + " 项 · " + esc(ago(s.createdAt)) + "</span>" +
        "</div>" +
        '<div class="snap-body' + (open ? "" : " hidden") + '" data-body="' + esc(s.id) + '">' +
        (open ? '<pre>加载中…</pre>' : "") + "</div></div>";
    });
    el("snapshots").innerHTML = html;

    Array.prototype.forEach.call(el("snapshots").querySelectorAll(".snap-head"), function (h) {
      h.addEventListener("click", function () {
        var id = h.getAttribute("data-id");
        state.openSnap[id] = !state.openSnap[id];
        renderSnapshots();
        if (state.openSnap[id]) loadSnapshotBody(id);
      });
    });
    Object.keys(state.openSnap).forEach(function (id) {
      if (state.openSnap[id]) loadSnapshotBody(id);
    });
  }

  function loadSnapshotBody(id) {
    if (!state.root) return;
    get("/api/snapshot?root=" + q(state.root) + "&id=" + q(id)).then(function (rec) {
      var box = el("snapshots").querySelector('[data-body="' + id.replace(/"/g, '\\"') + '"]');
      if (!box) return;
      var meta = rec.meta || {};
      var head = '<div style="padding:12px 16px" class="muted">' +
        "任务 " + esc(meta.taskName || meta.taskRef || "—") +
        " · 角色 " + esc(meta.agent || "—") +
        " · 哈希 " + esc(String(meta.hash || "").slice(0, 12)) +
        (meta.contextKey ? " · 会话 " + esc(meta.contextKey) : "") + "</div>";

      var dropped = rec.dropped || [];
      var dropList = "";
      if (dropped.length > 0) {
        dropList = '<div style="padding:0 16px 12px"><div class="muted" style="margin-bottom:6px">' +
          "被裁掉的候选（为什么它们没进上下文）</div><table><tbody>" +
          dropped.map(function (d) {
            return '<tr><td class="mono">' + esc(d.file) + "</td><td>" + esc(d.source) +
              '</td><td class="muted">' + esc(d.reason) + "</td><td class=\"muted\">" +
              bytes(d.bytes) + "</td></tr>";
          }).join("") + "</tbody></table></div>";
      }
      box.innerHTML = head + dropList + "<pre>" + esc(rec.block || "") + "</pre>";
    }).catch(function (e) {
      var box = el("snapshots").querySelector('[data-body="' + id.replace(/"/g, '\\"') + '"]');
      if (box) box.innerHTML = '<pre>加载失败: ' + esc(e.message) + "</pre>";
    });
  }

  // ---------------------------------------------------------------- 其它

  function renderSessions() {
    if (!state.root) { el("sessions").innerHTML = '<div class="empty">—</div>'; return; }
    get("/api/sessions?root=" + q(state.root)).then(function (res) {
      var list = res.sessions || [];
      if (list.length === 0) {
        el("sessions").innerHTML = '<div class="empty">没有会话指针。' +
          "指针由 <code>specrune task start</code> 写入，是活跃任务的唯一来源。</div>";
        return;
      }
      el("sessions").innerHTML = "<table><thead><tr><th>会话键</th><th>平台</th>" +
        "<th>活跃任务</th><th>最近活动</th></tr></thead><tbody>" +
        list.map(function (s) {
          return "<tr><td class=\"mono\">" + esc(s.contextKey) + "</td><td>" + esc(s.platform) +
            '</td><td class="mono">' + esc(s.taskRef || "—") + '</td><td class="muted">' +
            esc(ago(s.lastSeenAt)) + "</td></tr>";
        }).join("") + "</tbody></table>";
    }).catch(function () {
      el("sessions").innerHTML = '<div class="empty">读取失败</div>';
    });
  }

  function renderSubagents() {
    get("/api/subagents").then(function (res) {
      var list = res.subagents || [];
      if (list.length === 0) {
        el("subagents").innerHTML = '<div class="empty">没有子代理运行实例。</div>';
        return;
      }
      el("subagents").innerHTML = "<table><thead><tr><th>角色</th><th>状态</th>" +
        "<th>PID</th><th>任务</th><th>开始</th><th>事件</th></tr></thead><tbody>" +
        list.map(function (s) {
          return "<tr><td>" + esc(s.role) + "</td><td>" + pill(s.state) + "</td>" +
            '<td class="mono">' + s.pid + '</td><td class="mono">' + esc(s.taskRef || "—") +
            '</td><td class="muted">' + esc(ago(s.startedAt)) + '</td><td class="muted">' +
            (s.turnCount || 0) + "</td></tr>";
        }).join("") + "</tbody></table>";
    }).catch(function () {
      el("subagents").innerHTML = '<div class="empty">守护进程未运行</div>';
    });
  }

  function refresh() {
    return get("/api/status").then(function (s) {
      state.snap = s;
      renderStats();
      renderRepos();
      renderSnapshots();
      renderSessions();
      renderSubagents();
      if (state.root) loadRepo();
    }).catch(function (e) {
      el("alerts").innerHTML = '<div class="errbox">连接控制台后端失败: ' + esc(e.message) + "</div>";
    });
  }

  el("refresh").addEventListener("click", refresh);
  el("autobtn").addEventListener("click", function () {
    state.live = !state.live;
    el("autobtn").className = state.live ? "on" : "";
    el("autobtn").textContent = "实时刷新: " + (state.live ? "开" : "关");
  });

  // SSE：服务端推送 + 兜底 tick 都会触发一次拉取。
  // 用事件驱动而不是定时轮询，是因为「看板」的价值全在「变化立刻可见」。
  try {
    var es = new EventSource("/api/events");
    var pending = null;
    function onChange() {
      if (!state.live) return;
      if (pending) return;
      pending = setTimeout(function () { pending = null; refresh(); }, 150);
    }
    es.addEventListener("changed", onChange);
    es.addEventListener("tick", onChange);
    es.addEventListener("open", function () {
      el("dstatus").classList.add("on");
    });
    es.addEventListener("error", function () {
      // EventSource 会自己重连；这里只做视觉提示。
      el("dstatus").className = "dot warn";
    });
  } catch (e) {
    setInterval(refresh, 5000);
  }

  refresh();
})();
</script>
</body>
</html>
`
