// req:codex-host#codex-native-plugin
// 这里只生成个人市场源。插件登记、缓存与 Hook 信任归 Codex，安装器不代用户授权。
import { isDeepStrictEqual } from "node:util";
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  realpathSync,
  renameSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { dirname, isAbsolute, join, resolve } from "node:path";
import {
  goalFiles,
  hooksFile,
  iconFile,
  manifestFile,
  pluginFile,
  pluginFiles,
  supportsGoal,
  writeTree,
} from "./bundle.mjs";
import { configView } from "./native-config.mjs";
import { hookCommandForBinary } from "./session-hooks.mjs";

const market = "specrune-local";
const sourceDir = "specrune-marketplace";
export const pluginId = "specrune@" + market;
const marketplaceFile = ".agents/plugins/marketplace.json";
const ownerFile = ".specrune.json";
const pluginDir = "plugins/specrune/";
const legacyFiles = [marketplaceFile, pluginDir + manifestFile, pluginDir + hooksFile];
const iconFiles = [...legacyFiles, pluginDir + iconFile];
const sourceFiles = [...iconFiles, ...goalFiles.map((name) => pluginDir + name)];
const oldBinary = "skills/specrune-goal/scripts/specrune-goal";
const binaryFiles = [...sourceFiles, pluginDir + oldBinary];
const cacheFiles = (version) =>
  [manifestFile, hooksFile, iconFile, ...goalFiles, oldBinary].map((file) => version + "/" + file);
const validVersion = /^\d+\.\d+\.\d+(?:-[a-zA-Z0-9.-]+)?(?:\+[a-zA-Z0-9.-]+)?$/;
const json = (value) => JSON.stringify(value, null, 2) + "\n";
const hash = (value) => createHash("sha256").update(value).digest("hex");
const localPath = (path) => typeof path === "string" && isAbsolute(path) && !/^[/\\]{2}/.test(path);

function bundle(version, hooks, cli, host) {
  const events = hooks?.hooks ?? {};
  if (!validVersion.test(version) || !localPath(cli) || Object.keys(events).length !== 3)
    throw Error("Codex 插件模板或版本无效");
  for (const event of ["SessionStart", "UserPromptSubmit", "SubagentStart"]) {
    const groups = events[event];
    const commands = groups?.[0]?.hooks;
    if (
      !Array.isArray(groups) ||
      groups.length !== 1 ||
      !Array.isArray(commands) ||
      commands.length !== 1 ||
      commands[0]?.type !== "command" ||
      commands[0].command !== hookCommandForBinary(cli)
    )
      throw Error("无法确认 SpecRune 插件的三条 Hook 命令");
  }
  const marketplace = {
    name: market,
    interface: { displayName: "SpecRune" },
    plugins: [
      {
        name: "specrune",
        source: { source: "local", path: "./plugins/specrune" },
        policy: { installation: "AVAILABLE", authentication: "ON_USE" },
        category: "Productivity",
      },
    ],
  };
  const files = { [marketplaceFile]: pluginFile(json(marketplace)) };
  for (const [name, file] of Object.entries(pluginFiles(version, hooks, cli, host)))
    files[pluginDir + name] = file;
  const hashes = Object.fromEntries(
    Object.entries(files).map(([name, file]) => [name, hash(file.data)]),
  );
  files[ownerFile] = pluginFile(ownerManifest(version, hashes));
  return files;
}

function ownerManifest(version, hashes) {
  return json({ id: pluginId, version, hashes });
}

function check(path, directory) {
  const stat = lstatSync(path, { throwIfNoEntry: false });
  if (
    stat &&
    (stat.isSymbolicLink() || !(directory ? stat.isDirectory() : stat.isFile() && stat.nlink === 1))
  )
    throw Error("Codex 插件路径不安全，请核对 " + path);
  return stat;
}

// 允许补回缺失文件。目录里还有别的插件或用户文件时，不能换掉整个目录。
function readTree(dir, allowed, prefix = "", files = {}) {
  if (!check(dir, true)) return files;
  for (const entry of readdirSync(dir)) {
    const name = prefix + entry;
    const path = join(dir, entry);
    if (allowed.includes(name)) {
      const stat = check(path, false);
      const limit = name.endsWith("/" + oldBinary) ? 32 * 1024 * 1024 : 128 * 1024;
      if (stat.size > limit) throw Error("插件文件过大，请核对 " + path);
      files[name] = pluginFile(readFileSync(path), process.platform === "win32" ? 0o600 : stat.mode & 0o777);
    } else if (allowed.some((file) => file.startsWith(name + "/"))) {
      readTree(path, allowed, name + "/", files);
    } else throw Error("插件目录含其他内容，请先核对 " + path);
  }
  return files;
}

// 只识别 Codex 写出的表。遇到无法判定归属的写法须停止，避免覆盖同名市场。
function table(text, section, key) {
  const header = new RegExp(
    String.raw`^[ \t]*\[[ \t]*${section}[ \t]*\.[ \t]*["']?${key}["']?[ \t]*\][ \t]*(?:#.*)?$`,
    "m",
  );
  const match = text.match(header);
  if (!match && new RegExp(String.raw`(?:^|[\s.{"',])${key}["']?[ \t]*[.=]`, "m").test(text))
    throw Error("无法核对 Codex 配置，请检查 " + key);
  // Codex 移除插件会删除整张表，包括用户附加的字段和子表。
  if (new RegExp(String.raw`^\s*\[\[?\s*${section}\s*\.\s*["']?${key}["']?\s*\.`, "m").test(text))
    throw Error("Codex 插件表中有额外配置，请先核对 " + key);
  if (!match) return null;
  const body = text.slice(match.index + match[0].length).split(/^\s*\[/m, 1)[0];
  const field = section === "plugins" ? /^enabled\s*=/ : /^source(?:_type)?\s*=/;
  for (const line of body.split("\n").map((line) => line.trim())) {
    if (line && !line.startsWith("#") && !field.test(line))
      throw Error("Codex 插件表中有额外配置，请先核对 " + key);
  }
  return body;
}

// Codex 用真实路径登记本地源，macOS 的 /var 会展开为 /private/var。
function sourcePath(root) {
  return join(realpathSync.native(root), sourceDir);
}

function localMarket(listed, root) {
  const path = sourcePath(root);
  return (
    /^\s*source_type\s*=\s*(?:"local"|'local')\s*(?:#.*)?$/m.test(listed) &&
    listed.split("\n").some((line) => {
      const value = line.trim().match(/^source\s*=\s*(.*)$/)?.[1];
      return value === JSON.stringify(path) || value === `'${path}'`;
    })
  );
}

// 判断失败后能否回写原文件时，只剔除 Codex 生成的两张表。额外字段、注释和子表
// 即使位于受管表内，也可能是用户的并发修改。
function outsideRegistrations(text, path) {
  const lines = text.replaceAll("\r\n", "\n").split("\n");
  const rest = [];
  for (let i = 0; i < lines.length; i++) {
    const header = lines[i].replace(/^\[["'](marketplaces|plugins)["']\./, "[$1.");
    if (
      header === `[marketplaces.${market}]` &&
      lines[i + 1] === 'source_type = "local"' &&
      (lines[i + 2] === "source = " + JSON.stringify(path) || lines[i + 2] === `source = '${path}'`)
    )
      i += 2;
    else if (
      header === `[plugins."${pluginId}"]` &&
      /^enabled = (true|false)$/.test(lines[i + 1])
    )
      i++;
    else {
      rest.push(lines[i]);
      continue;
    }
    // Codex 会在新增表前插入空行，并补齐文件末尾换行。
    if (rest.at(-1) === "") rest.pop();
  }
  return rest.join("\n").replace(/\n+$/, "");
}

function cliCommand(codex, root, ...args) {
  const argv = ["plugin", ...args, "--json"];
  if (process.platform === "win32" && /\.cmd$/i.test(codex)) {
    const script = join(dirname(codex), "node_modules", "@openai", "codex", "bin", "codex.js");
    if (!check(script, false)) throw Error("未找到 Codex CLI 的 npm 入口");
    argv.unshift(script);
    codex = process.execPath;
  }
  const result = spawnSync(codex, argv, {
    cwd: root,
    env: { ...process.env, CODEX_HOME: root },
    windowsHide: true,
    timeout: 12_000,
    encoding: "utf8",
    maxBuffer: 512 * 1024,
  });
  if (result.error || result.status !== 0)
    throw Error(
      "Codex 插件操作失败：" +
        (result.error?.message || result.stderr.trim().slice(0, 400) || args[0]),
    );
  return JSON.parse(result.stdout);
}

export function codexPlugin({ root, cli, version, hooks, codex, host = process }) {
  if (!localPath(root) || dirname(root) === root || root !== resolve(root))
    throw Error("CODEX_HOME 必须是本机用户目录");
  const source = join(root, sourceDir);
  const cache = join(root, "plugins", "cache", market, "specrune");
  const config = join(root, "config.toml");
  // 查询和卸载时共享 CLI 可能已被移除，按现有清单校验归属，不构造备用命令。
  const expected = cli && hooks ? bundle(version, hooks, cli, host) : null;
  const supported = supportsGoal(host);

  function checkPaths() {
    for (const dir of [
      root,
      join(root, "plugins"),
      join(root, "plugins", "cache"),
      dirname(cache),
      cache,
    ])
      check(dir, true);
  }

  function inspect() {
    checkPaths();
    const configStat = check(config, false);
    const text = configStat ? readFileSync(config, "utf8") : "";
    const view = configView(text);
    const listed = table(view, "marketplaces", market);
    const registered = table(view, "plugins", pluginId);
    if (listed !== null && !localMarket(listed, root))
      throw Error("Codex 已配置其他同名插件市场，请核对 " + config);
    const files = readTree(source, [ownerFile, ...binaryFiles]);
    const owner = files[ownerFile] && JSON.parse(files[ownerFile].data);
    if (
      (check(source, true) && !owner) ||
      (owner && (owner.id !== pluginId || !validVersion.test(owner.version)))
    )
      throw Error("已有未受管理的 SpecRune 插件目录，请先核对 " + source);
    // 仅接受现行清单和旧版纯 Hooks、带图标、带独立程序三种完整清单。
    const names = Object.keys(owner?.hashes ?? {}).sort();
    const managed = [legacyFiles, iconFiles, sourceFiles, binaryFiles].find((entries) =>
      isDeepStrictEqual(names, [...entries].sort()),
    );
    if (
      owner &&
      (!managed ||
        !managed.every((name) => /^[0-9a-f]{64}$/.test(owner.hashes[name])) ||
        files[ownerFile].data.toString() !== ownerManifest(owner.version, owner.hashes))
    )
      throw Error("插件清单已修改，请先核对 " + join(source, ownerFile));
    for (const [name, { data }] of Object.entries(files)) {
      if (name !== ownerFile && owner.hashes?.[name] !== hash(data))
        throw Error("插件文件已修改，请先核对 " + join(source, name));
    }
    const old = owner?.version ?? version;
    if (!validVersion.test(old)) throw Error("无法确认 Codex 插件版本");
    const allowed = cacheFiles(old);
    const cached = readTree(cache, allowed);
    for (const [name, { data }] of Object.entries(cached)) {
      const rel = pluginDir + name.slice(old.length + 1);
      const fingerprint = owner ? owner.hashes[rel] : expected?.[rel] && hash(expected[rel].data);
      if (hash(data) !== fingerprint)
        throw Error("Codex 插件缓存已修改，请先核对 " + join(cache, name));
    }
    if (!owner && listed === null && (registered !== null || Object.keys(cached).length))
      throw Error("已存在其他来源的 Codex 插件，请核对 " + pluginId);
    const installed = !!owner || listed !== null;
    const goalInstalled =
      (managed === sourceFiles || managed === binaryFiles) &&
      goalFiles.every((name) => files[pluginDir + name] && cached[old + "/" + name]) &&
      (managed !== binaryFiles ||
        !!(files[pluginDir + oldBinary]?.mode & 0o100) && !!(cached[old + "/" + oldBinary]?.mode & 0o100));
    const ready =
      !!(
        expected &&
        owner &&
        listed &&
        registered &&
        /^\s*enabled\s*=\s*true\s*(?:#.*)?$/m.test(registered)
      ) &&
      files[ownerFile].data.equals(expected[ownerFile].data) &&
      Object.keys(expected).every((name) => files[name]) &&
      Object.keys(cached).length === managed.length - 1 &&
      (!supported || goalInstalled);
    return {
      installed,
      incomplete: installed && !ready,
      goal: {
        supported,
        installed: goalInstalled,
        hook: goalInstalled && ready,
        runtime: goalInstalled ? (managed === binaryFiles ? "go" : "cli") : null,
      },
      listed: listed !== null,
      files,
      cached,
      text,
      configStat,
    };
  }

  function verifySource(files) {
    if (!isDeepStrictEqual(readTree(source, [ownerFile, ...binaryFiles]), files))
      throw Error("Codex 市场源同时被修改，已保留现场，请核对 " + source);
  }

  function apply(install) {
    const before = inspect();
    if (install && !expected) throw Error("缺少共享 SpecRune CLI 或 Hooks 模板");
    if (before.installed === install && (!install || !before.incomplete)) return;
    if (!localPath(codex)) throw Error("未找到支持原生插件的 Codex CLI");
    mkdirSync(root, { recursive: true, mode: 0o700 });
    const stage = mkdtempSync(join(root, ".specrune-install-"));
    const previous = join(stage, "previous");
    const command = (...args) => cliCommand(codex, root, ...args);
    let changed = false;
    let cleaned = false;
    try {
      if (install) {
        const next = join(stage, "next");
        writeTree(next, expected);
        verifySource(before.files);
        if (check(source, true)) renameSync(source, previous);
        renameSync(next, source);
        changed = true;
        const result = command("marketplace", "add", source);
        if (result.marketplaceName !== market || resolve(result.installedRoot) !== sourcePath(root))
          throw Error("Codex 市场安装目录不匹配");
        // 市场注册与缓存替换是两次 CLI 调用。检查前一次执行期间是否有人改过源或缓存。
        verifySource(expected);
        checkPaths();
        const allowed = [...Object.keys(before.cached), ...cacheFiles(version)];
        if (!isDeepStrictEqual(readTree(cache, allowed), before.cached))
          throw Error("Codex 插件缓存同时被修改，请核对 " + cache);
        const added = command("add", pluginId);
        const after = inspect();
        if (
          added.pluginId !== pluginId ||
          added.version !== version ||
          !after.installed ||
          after.incomplete
        )
          throw Error("Codex 未启用完整的 SpecRune 插件");
      } else {
        changed = true;
        if (command("remove", pluginId).pluginId !== pluginId) throw Error("Codex 插件未移除");
        if (before.listed && command("marketplace", "remove", market).marketplaceName !== market)
          throw Error("Codex 插件市场未移除");
        verifySource(before.files);
        if (check(source, true)) renameSync(source, previous);
        if (inspect().installed) throw Error("Codex 插件仍已登记");
      }
      cleaned = true;
    } catch (error) {
      try {
        // 源目录和 Codex 持有的文件各自回退，某处存在并发编辑不妨碍恢复另一处。
        try {
          if (changed && install) {
            verifySource(expected);
            renameSync(source, join(stage, "failed"));
          }
          if (check(previous, true)) renameSync(previous, source);
        } finally {
          if (changed) restore(before, stage);
        }
        cleaned = true;
      } catch (rollback) {
        throw Error(`Codex 插件回退失败，请检查 ${stage} 和安装备份：${rollback.message}`, {
          cause: error,
        });
      }
      throw error;
    } finally {
      // 回退失败时保留暂存目录中的原件。
      if (cleaned) rmSync(stage, { recursive: true, force: true });
    }
  }

  function restore(before, stage) {
    checkPaths();
    const saved = join(stage, "config.toml");
    if (before.configStat)
      writeFileSync(saved, before.text, { mode: before.configStat.mode & 0o777 });
    restoreCache(before, stage);
    const path = sourcePath(root);
    const previous = outsideRegistrations(before.text, path);
    const current = check(config, false);
    const text = current ? readFileSync(config, "utf8") : "";
    if (!!current === !!before.configStat && text === before.text) return;
    if (outsideRegistrations(text, path) !== previous)
      throw Error("Codex 配置同时被修改，已保留现场，请核对 " + config);
    if (before.configStat) renameSync(saved, config);
    else rmSync(config, { force: true });
  }

  function restoreCache(before, stage) {
    // CLI 失败前可能已经替换了缓存。仅在文件仍可归属于这次操作时原样恢复。
    const allowed = [...Object.keys(before.cached), ...cacheFiles(version)];
    const after = readTree(cache, allowed);
    if (isDeepStrictEqual(after, before.cached)) return;
    for (const [name, data] of Object.entries(after)) {
      const ours = pluginDir + name.slice(version.length + 1);
      if (
        !isDeepStrictEqual(data, before.cached[name]) &&
        !(expected && name.startsWith(version + "/") && isDeepStrictEqual(data, expected[ours]))
      )
        throw Error("Codex 插件缓存同时被修改，请核对 " + join(cache, name));
    }
    if (check(cache, true)) renameSync(cache, join(stage, "failed-cache"));
    writeTree(cache, before.cached);
  }

  const { installed, incomplete, goal } = inspect();
  return {
    installed,
    incomplete,
    goal,
    path: join(source, pluginDir, hooksFile),
    install: () => apply(true),
    uninstall: () => apply(false),
  };
}
