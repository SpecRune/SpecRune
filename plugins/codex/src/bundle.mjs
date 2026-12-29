// 原生市场安装和独立导出共用同一组文件。Codex 负责注册和 Hook 信任。
import {
  chmodSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  renameSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { dirname, isAbsolute, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { cliCommand, defaultHooks, goalHook, hookCommandForBinary } from "./session-hooks.mjs";

const pkg = fileURLToPath(new URL("..", import.meta.url));
const usage = "specrune-codex bundle --out <新目录> [--cli <specrune 绝对路径>]";
export const manifestFile = ".codex-plugin/plugin.json";
export const hooksFile = "hooks/hooks.json";
export const iconFile = "assets/specrune.svg";
const skill = "skills/specrune-goal/";
export const goalFiles = [skill + "SKILL.md", skill + "agents/openai.yaml"];

export function supportsGoal({ platform, arch } = process) {
  return ["darwin", "linux"].includes(platform) && ["arm64", "x64"].includes(arch);
}

export function goalSkill(cli, namespaced = false) {
  const source = readFileSync(join(pkg, "goal/specrune-goal/SKILL.md"), "utf8");
  const body = namespaced ? source.replaceAll("$specrune-goal", "$specrune:specrune-goal") : source;
  const command = cliCommand(cli);
  // 路径包含反引号时，保留 Markdown 代码范围和 shell 所需的转义。
  const fence = command.includes("`") ? "``" : "`";
  return body.replace(/`specrune ([^`\n]+)`/g, (_, args) => fence + command + " " + args + fence);
}

export function pluginFile(data, mode = 0o600) {
  return { data: Buffer.isBuffer(data) ? data : Buffer.from(data), mode };
}

export function pluginFiles(version, template, cli, host = process) {
  const icon = "./" + iconFile;
  const hooks = { ...template.hooks };
  const manifest = {
    name: "specrune",
    version,
    description: "SpecRune 会话上下文与工作流 Hooks",
    interface: {
      displayName: "SpecRune",
      composerIcon: icon,
      composerIconDark: icon,
      logo: icon,
      logoDark: icon,
      brandColor: "#242943",
    },
  };
  const files = { [iconFile]: pluginFile(readFileSync(join(pkg, iconFile))) };
  if (supportsGoal(host)) {
    const source = join(pkg, "goal/specrune-goal");
    files[skill + "SKILL.md"] = pluginFile(goalSkill(cli, true));
    files[skill + "agents/openai.yaml"] = pluginFile(readFileSync(join(source, "agents/openai.yaml")));
    manifest.skills = "./skills/";
    manifest.interface.shortDescription = "规划、评审和归档已授权的 SpecRune 任务";
    manifest.interface.category = "Productivity";
    manifest.interface.developerName = "SpecRune";
    manifest.description = "SpecRune 会话上下文、工作流与单任务 Goal";
    hooks.PreToolUse = [{ matcher: "Bash", hooks: [goalHook(cli)] }];
  }
  return {
    [manifestFile]: pluginFile(JSON.stringify(manifest, null, 2) + "\n"),
    [hooksFile]: pluginFile(JSON.stringify({ ...template, hooks }, null, 2) + "\n"),
    ...files,
  };
}

export function writeTree(dir, files) {
  for (const [name, { data, mode }] of Object.entries(files)) {
    const path = join(dir, name);
    mkdirSync(dirname(path), { recursive: true, mode: 0o700 });
    writeFileSync(path, data, { flag: "wx", mode });
    if (process.platform !== "win32") chmodSync(path, mode);
  }
}

export function exportBundle(out, cli) {
  if (lstatSync(out, { throwIfNoEntry: false })) throw new Error("输出路径已存在 " + out);
  if (cli && (!isAbsolute(cli) || /[\r\n]/.test(cli))) throw new Error("需要本机 CLI 绝对路径");
  const { version } = JSON.parse(readFileSync(join(pkg, "package.json"), "utf8"));
  const hooks = JSON.parse(defaultHooks(hookCommandForBinary(cli)));
  const files = pluginFiles(version, hooks, cli);
  const temp = mkdtempSync(join(dirname(out), ".specrune-bundle-"));
  try {
    writeTree(temp, files);
    if (lstatSync(out, { throwIfNoEntry: false })) throw new Error("输出路径已存在 " + out);
    renameSync(temp, out);
  } finally {
    rmSync(temp, { recursive: true, force: true });
  }
}

export function main(args) {
  if (args[0] === "--help" || args[0] === "-h") {
    console.log(usage);
    return 0;
  }
  const [flag, out, option, cli] = args;
  if (flag !== "--out" || !out || !(args.length === 2 || (args.length === 4 && option === "--cli" && cli))) {
    console.error(usage);
    return 2;
  }
  exportBundle(resolve(out), cli);
  console.log("已导出 Codex 插件 " + resolve(out));
  return 0;
}
