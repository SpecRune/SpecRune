// 独立 Goal 安装无需加载宿主安装核心，仍与宿主共用清单和命令模板。
import { readFileSync, readdirSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const PKG_ROOT = fileURLToPath(new URL("..", import.meta.url));

// protocol 是后端钩子帧协议的版本，不是产品版本。插件只检查它，产品命令可以
// 自由演进而不打断已装插件（.specrune/spec/guides/agent-plugin-contract.md）。
export const PROTOCOL = 1;

export const AGENTS_REL = "agents";
export const HOOKS_REL = "hooks.json";

// 文件模式的裸命令用于 PATH 回退。独立 Goal 安装还要核对清单、事件和模板。
export const HOOK_COMMAND = "specrune codex-hook";
export const HOOK_SUBCOMMAND = "codex-hook";
export const STATE_REL = ".specrune/.state/plugins/codex.json";

// templateAgents 读包内 agents/*.toml，返回安装后的 POSIX 相对路径与正文。
// 排序让安装计划与状态文件稳定：每次 install 给出不同顺序会让「这次改了什么」
// 没法用 diff 看。
//
// 文件名用连字符（specrune-implement.toml），与旧 CLI 写的下划线
// （specrune_implement.toml）区分开：旧 CLI 只写下划线文件，
// 不会把插件当前安装误判成旧装配再删掉。Codex 以 TOML 内的 name 字段为身份，
// 文件名只影响磁盘可读性。
export function templateAgents() {
  const abs = join(PKG_ROOT, AGENTS_REL);
  return readdirSync(abs)
    .filter((name) => name.endsWith(".toml"))
    .sort()
    .map((name) => ({
      rel: `${AGENTS_REL}/${name}`,
      content: readFileSync(join(abs, name), "utf8"),
    }));
}

export function validAgentFiles(files) {
  if (!Array.isArray(files)) return false;
  const agents = new Set(templateAgents().map((file) => file.rel));
  return files.every((file) =>
    agents.delete(file?.path) && typeof file.sha256 === "string" && /^[a-f0-9]{64}$/.test(file.sha256)
  );
}

// hookCommandForBinary 把「要执行的 CLI 路径」写成 hook 命令。空路径表示
// 解析不到 CLI，保留裸命令回退 PATH。
export function hookCommandForBinary(binary) {
  if (!binary) return HOOK_COMMAND;
  return `${JSON.stringify(resolve(binary))} ${HOOK_SUBCOMMAND}`;
}

// defaultHooks 直接取包内 hooks.json：命令等于裸命令时逐字节返回，保持全新
// 安装与包内模板一致；把模板里的裸命令
// 换成共享 CLI 的绝对路径，返回结构与 merge 产物同形。
export function defaultHooks(command = HOOK_COMMAND) {
  const raw = readFileSync(join(PKG_ROOT, HOOKS_REL), "utf8");
  if (command === HOOK_COMMAND) return raw;
  const doc = JSON.parse(raw);
  for (const groups of Object.values(doc.hooks ?? {})) {
    if (!Array.isArray(groups)) continue;
    for (const group of groups) {
      if (!Array.isArray(group?.hooks)) continue;
      for (const entry of group.hooks) {
        if (entry && typeof entry === "object" && entry.command === HOOK_COMMAND) {
          entry.command = command;
        }
      }
    }
  }
  return JSON.stringify(doc, null, 2) + "\n";
}
