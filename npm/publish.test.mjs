import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

import { buildPlan, normalizeDistTag, publish } from "./publish.mjs";

const npmDir = path.dirname(fileURLToPath(import.meta.url));
const publishScript = path.join(npmDir, "publish.mjs");

const VERSION = "1.2.3";
const PARENT = "specrune";
// 独立抄一遍期望顺序：不能从被测代码里取，否则排序写错了测试照样绿。
const PLATFORM_PACKAGES = [
  "specrune-darwin-arm64",
  "specrune-darwin-x64",
  "specrune-linux-arm64",
  "specrune-linux-x64",
  "specrune-windows-arm64",
  "specrune-windows-x64",
];
// 插件包与平台包没有发布顺序依赖，合并后统一按包名排序。
const PLUGIN_PACKAGES = [
  "specrune-claude",
  "specrune-codex",
  "specrune-dsh-host",
  "specrune-opencode",
  "specrune-pi",
];
const ALL_PACKAGES = [...PLATFORM_PACKAGES, ...PLUGIN_PACKAGES].sort();

function writeJson(file, value) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, `${JSON.stringify(value, null, 2)}\n`);
}

function makeStagedTree(t, { version = VERSION, omit = [], versions = {}, optionalVersions = {} } = {}) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "specrune-publish-"));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));

  // 故意按倒序写入：计划必须按包名排序，而不是照 optionalDependencies 的键序。
  for (const name of [...PLATFORM_PACKAGES].reverse()) {
    if (omit.includes(name)) continue;
    writeJson(path.join(dir, name, "package.json"), {
      name,
      version: versions[name] ?? version,
    });
  }

  for (const name of [...PLUGIN_PACKAGES].reverse()) {
    if (omit.includes(name)) continue;
    writeJson(path.join(dir, name, "package.json"), {
      name,
      version: versions[name] ?? version,
    });
  }

  writeJson(path.join(dir, PARENT, "package.json"), {
    name: PARENT,
    version,
    optionalDependencies: Object.fromEntries(
      [...PLATFORM_PACKAGES].reverse().map((name) => [name, optionalVersions[name] ?? version]),
    ),
  });

  // 清单始终列出全部 12 个包：omit 模拟「清单完整但目录丢了」，让 publish 报出
  // 具体缺哪个包，而不是靠数量判断。
  writeJson(path.join(dir, ".specrune-npm-stage"), {
    version,
    packages: [PARENT, ...PLATFORM_PACKAGES, ...PLUGIN_PACKAGES],
  });

  return { dir };
}

function runPublish(args) {
  return spawnSync(process.execPath, [publishScript, ...args], { encoding: "utf8" });
}

function noop() {}

function makeFakeNpm({
  published = [],
  failPublishOn = null,
  stagedConflictOn = null,
  invisible = [],
  viewError = null,
} = {}) {
  const calls = [];
  const exec = (args) => {
    calls.push(args);
    const [command, spec] = args;

    if (command === "view") {
      if (viewError) return { status: 1, stdout: "", stderr: viewError };
      const at = spec.lastIndexOf("@");
      const name = spec.slice(0, at);
      const version = spec.slice(at + 1);
      if (published.includes(spec)) {
        return { status: 0, stdout: `${JSON.stringify(version)}\n`, stderr: "" };
      }
      return {
        status: 1,
        stdout: "",
        stderr: [
          "npm error code E404",
          `npm error 404 Not Found - GET https://registry.npmjs.org/${name} - Not found`,
          `npm error 404  '${spec}' is not in this registry.`,
        ].join("\n"),
      };
    }

    if (command === "publish") {
      const name = path.basename(spec);
      if (failPublishOn && name === failPublishOn) {
        return { status: 1, stdout: "", stderr: "npm error code E403\nnpm error 403 Forbidden" };
      }
      if (stagedConflictOn && name === stagedConflictOn) {
        return {
          status: 1,
          stdout: "",
          stderr: [
            `npm error code E409`,
            `npm error 409 Conflict - PUT https://registry.npmjs.org/${name} - Cannot publish over previously staged version "${VERSION}".`,
          ].join("\n"),
        };
      }
      // 发布成功后 registry 应能查到；invisible 模拟上传被接受但版本永远不可见。
      if (!invisible.includes(name)) published.push(`${name}@${VERSION}`);
      return { status: 0, stdout: "", stderr: "" };
    }

    throw new Error(`意外的 npm 调用：${args.join(" ")}`);
  };

  const publishedNames = () =>
    calls.filter((args) => args[0] === "publish").map((args) => path.basename(args[1]));

  return { calls, exec, publishedNames };
}

test("发布计划：平台包与插件包按包名排序，父包最后", (t) => {
  const { dir } = makeStagedTree(t);

  const plan = buildPlan(dir);
  assert.equal(plan.version, VERSION);
  assert.deepEqual(
    plan.items.map((item) => item.name),
    [...ALL_PACKAGES, PARENT],
  );
  assert.deepEqual(
    plan.items.map((item) => item.parent),
    [...ALL_PACKAGES.map(() => false), true],
  );
  for (const item of plan.items) assert.equal(item.version, VERSION);
  for (const name of PLUGIN_PACKAGES) {
    assert.ok(
      plan.items.some((item) => item.name === name),
      `发布计划缺少插件包 ${name}`,
    );
  }
});

test("计划在不完整或版本漂移的 stage 产物上给可操作错误", (t) => {
  const missing = makeStagedTree(t, { omit: ["specrune-darwin-arm64"] });
  assert.throws(
    () => buildPlan(missing.dir),
    (error) => /缺少包 specrune-darwin-arm64/.test(error.message) && /npm\/stage\.mjs/.test(error.message),
  );

  const missingPlugin = makeStagedTree(t, { omit: ["specrune-pi"] });
  assert.throws(
    () => buildPlan(missingPlugin.dir),
    (error) => /缺少包 specrune-pi/.test(error.message) && /全部 12 个包/.test(error.message),
  );

  const drifted = makeStagedTree(t, { versions: { "specrune-linux-x64": "9.9.9" } });
  assert.throws(
    () => buildPlan(drifted.dir),
    (error) => /9\.9\.9/.test(error.message) && /不一致/.test(error.message),
  );

  const pluginDrift = makeStagedTree(t, { versions: { "specrune-claude": "9.9.9" } });
  assert.throws(
    () => buildPlan(pluginDrift.dir),
    (error) => /specrune-claude/.test(error.message) && /不一致/.test(error.message),
  );

  // 平台包本体版本没漂，但父包声明了另一个版本：发出去会让安装端解析到不存在的版本。
  const depDrift = makeStagedTree(t, { optionalVersions: { "specrune-linux-x64": "9.9.9" } });
  assert.throws(
    () => buildPlan(depDrift.dir),
    (error) => /optionalDependencies\.specrune-linux-x64/.test(error.message) && /9\.9\.9/.test(error.message),
  );
});

test("发布计划只信 stage 清单：缺清单、清单缺项、版本漂移都拒绝", (t) => {
  const { dir } = makeStagedTree(t);

  fs.rmSync(path.join(dir, ".specrune-npm-stage"));
  assert.throws(
    () => buildPlan(dir),
    (error) => /不是 npm\/stage\.mjs 的产物/.test(error.message) && /npm\/stage\.mjs/.test(error.message),
  );

  // 清单少一个包：即使目录都在，也不能静默按 11 个发。
  writeJson(path.join(dir, ".specrune-npm-stage"), {
    version: VERSION,
    packages: [PARENT, ...PLATFORM_PACKAGES, ...PLUGIN_PACKAGES.filter((name) => name !== "specrune-pi")],
  });
  assert.throws(
    () => buildPlan(dir),
    (error) =>
      /应有 12 个包/.test(error.message) &&
      /实际 11 个/.test(error.message) &&
      /specrune-opencode/.test(error.message) &&
      /npm\/stage\.mjs/.test(error.message),
  );

  // 清单记录的版本必须与父包一致，否则计划里的版本来源不可信。
  writeJson(path.join(dir, ".specrune-npm-stage"), {
    version: "9.9.9",
    packages: [PARENT, ...PLATFORM_PACKAGES, ...PLUGIN_PACKAGES],
  });
  assert.throws(
    () => buildPlan(dir),
    (error) => /记录的版本 9\.9\.9/.test(error.message) && /不一致/.test(error.message),
  );
});

test("dist-tag 校验：只接受非版本范围、URL 安全的标签", () => {
  for (const tag of ["latest", "next", "beta.1", "rc-1"]) {
    assert.equal(normalizeDistTag(tag), tag);
  }
  for (const tag of ["", "1.2.3", "v1.2.3", "2024", "^1", "*", "x", "X", "x.x", "X.x", "vx", "vx.x", "a b", "beta/1"]) {
    assert.throws(() => normalizeDistTag(tag), /非法 dist-tag|缺少 --tag/, `应当拒绝 ${JSON.stringify(tag)}`);
  }
});

test("--dry-run 输出 11 个包在前、父包最后，且不调用 npm", (t) => {
  const { dir } = makeStagedTree(t);

  const result = runPublish(["--dir", dir, "--tag", "next", "--dry-run"]);
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /dist-tag next/);
  assert.match(result.stdout, /dry-run/);

  const names = result.stdout
    .split("\n")
    .map((line) => line.match(/^\s+\d+\.\s+([^\s（]+)/))
    .filter(Boolean)
    .map((match) => match[1].split("@")[0]);
  assert.deepEqual(names, [...ALL_PACKAGES, PARENT]);
  assert.match(result.stdout, /specrune@1\.2\.3（父包，最后发布）/);
  assert.match(result.stdout, /specrune-opencode@1\.2\.3/);
  assert.match(result.stdout, /specrune-dsh-host@1\.2\.3/);

  publish({
    dir,
    tag: "latest",
    dryRun: true,
    exec: () => {
      throw new Error("dry-run 不该调用 npm");
    },
    log: noop,
  });
});

test("--tag 默认 latest", (t) => {
  const { dir } = makeStagedTree(t);

  const result = runPublish(["--dir", dir, "--dry-run"]);
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /dist-tag latest/);
});

test("已存在的版本跳过，其余按计划顺序发布", (t) => {
  const { dir } = makeStagedTree(t);
  const already = ["specrune-darwin-x64", "specrune-linux-x64", PARENT];
  const fake = makeFakeNpm({ published: already.map((name) => `${name}@${VERSION}`) });

  const result = publish({ dir, tag: "next", exec: fake.exec, log: noop });

  const expectedPublished = ALL_PACKAGES.filter((name) => !already.includes(name));
  assert.deepEqual(fake.publishedNames(), expectedPublished);
  assert.deepEqual(
    result.published.map((item) => item.name),
    expectedPublished,
  );
  assert.deepEqual(
    result.skipped.map((item) => item.name),
    ["specrune-darwin-x64", "specrune-linux-x64", PARENT],
  );

  const publishCall = fake.calls.find((args) => args[0] === "publish");
  assert.deepEqual(publishCall.slice(2), [
    "--tag",
    "next",
    "--access",
    "public",
    "--ignore-scripts",
  ]);
});

test("平台包发布失败立即中止，不碰父包", (t) => {
  const { dir } = makeStagedTree(t);
  const failed = "specrune-linux-arm64";
  const fake = makeFakeNpm({ failPublishOn: failed });

  assert.throws(
    () => publish({ dir, tag: "latest", exec: fake.exec, log: noop }),
    (error) => new RegExp(failed).test(error.message) && /父包尚未发布/.test(error.message),
  );

  assert.deepEqual(fake.publishedNames(), [
    "specrune-claude",
    "specrune-codex",
    "specrune-darwin-arm64",
    "specrune-darwin-x64",
    "specrune-dsh-host",
    failed,
  ]);
  assert.equal(
    fake.calls.some((args) => args[0] === "view" && args[1] === `${PARENT}@${VERSION}`),
    false,
    "平台包失败后不应再查询或发布父包",
  );
});

test("发布成功但 registry 始终查不到版本时报错，不把坏版本留在线上", (t) => {
  const { dir } = makeStagedTree(t);
  const hidden = "specrune-darwin-arm64";
  const fake = makeFakeNpm({ invisible: [hidden] });

  assert.throws(
    () =>
      publish({
        dir,
        tag: "latest",
        exec: fake.exec,
        log: noop,
        verify: { attempts: 2, intervalMs: 0, sleep: noop },
      }),
    (error) =>
      new RegExp(`${hidden}@${VERSION}`).test(error.message) &&
      /等待窗口内未出现该版本/.test(error.message) &&
      /稍后用 npm view 复查/.test(error.message),
  );

  assert.equal(fake.publishedNames().includes(PARENT), false, "校验失败后不应继续发父包");
});

test("registry 报幽灵 staged 冲突时提示推进版本号", (t) => {
  const { dir } = makeStagedTree(t);
  const fake = makeFakeNpm({ stagedConflictOn: "specrune-darwin-arm64" });

  assert.throws(
    () => publish({ dir, tag: "latest", exec: fake.exec, log: noop }),
    (error) =>
      /同版本的 staged 记录/.test(error.message) &&
      /npm\/cli#9889/.test(error.message) &&
      /下一个补丁号/.test(error.message),
  );
});

test("registry 查询遇到非 404 错误时中止，不盲目发布", (t) => {
  const { dir } = makeStagedTree(t);
  const fake = makeFakeNpm({ viewError: "npm error code E401\nnpm error Unable to authenticate" });

  assert.throws(
    () => publish({ dir, tag: "latest", exec: fake.exec, log: noop }),
    (error) => /查询 registry 失败/.test(error.message) && /E401/.test(error.message),
  );
  assert.deepEqual(fake.publishedNames(), []);
});

test("CLI 拒绝非法 dist-tag 并打印用法", (t) => {
  const { dir } = makeStagedTree(t);

  const result = runPublish(["--dir", dir, "--tag", "1.2.3", "--dry-run"]);
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /非法 dist-tag/);
  assert.match(result.stderr, /用法: node npm\/publish\.mjs/);
});

test("CLI 未知参数直接失败并打印用法", (t) => {
  const { dir } = makeStagedTree(t);

  const result = runPublish(["--dir", dir, "--nope"]);
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /未知参数 --nope/);
  assert.match(result.stderr, /用法: node npm\/publish\.mjs/);
});

test("CLI --help 打印用法", () => {
  const result = runPublish(["--help"]);
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /--dry-run/);
});
