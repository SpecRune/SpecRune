import assert from "node:assert/strict";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { codexPlugin, pluginId } from "../src/native-plugin.mjs";

const real = process.env.WF_CODEX;

function fixture(run) {
  const dir = realpathSync(mkdtempSync(join(tmpdir(), "specrune-codex-plugin-")));
  const root = join(dir, "Codex 家目录 & spaces");
  const config = join(root, "config.toml");
  const source = join(root, "specrune-marketplace");
  const cli = join(dir, "bin", "specrune");
  const version = "0.14.0";
  const cache = join(root, "plugins/cache/specrune-local/specrune", version);
  const hooks = JSON.parse(readFileSync(new URL("../hooks.json", import.meta.url), "utf8"));
  for (const groups of Object.values(hooks.hooks)) {
    for (const group of groups)
      for (const hook of group.hooks) hook.command = JSON.stringify(cli) + " codex-hook";
  }
  const codex = process.platform === "win32" ? join(dir, "codex.cmd") : join(dir, "codex");
  const script =
    process.platform === "win32" ? join(dir, "node_modules/@openai/codex/bin/codex.js") : codex;
  const options = { root, cli, version, hooks, codex };
  const get = (overrides) => codexPlugin({ ...options, ...overrides });
  const homeKeys = [
    "HOME",
    "USERPROFILE",
    "CFFIXED_USER_HOME",
    "XDG_CONFIG_HOME",
    "XDG_DATA_HOME",
    "LOCALAPPDATA",
    "APPDATA",
  ];
  const saved = homeKeys.map((key) => [key, process.env[key]]);
  try {
    for (const key of homeKeys) process.env[key] = dir;
    return run({ dir, root, config, source, cache, get, script, hooks });
  } finally {
    for (const [key, value] of saved) {
      if (value === undefined) delete process.env[key];
      else process.env[key] = value;
    }
    rmSync(dir, { recursive: true, force: true });
  }
}

function write(path, text) {
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, text, { mode: 0o700 });
}

// 用独立进程模拟 CLI 的落盘和部分失败。使用真实 CLI 的用例也不会运行 Hook。
const shim = `#!/usr/bin/env node
const fs=require('node:fs'), {join}=require('node:path')
const root=process.env.CODEX_HOME
const config=join(root,'config.toml')
const cache=join(root,'plugins/cache/specrune-local/specrune')
const [plugin,cmd,key,source]=process.argv.slice(2)
if(plugin!=='plugin')process.exit(1)
let out
if(cmd==='marketplace' && key==='add'){
  const current=fs.existsSync(config) ? fs.readFileSync(config,'utf8'):''
  const prefix=current ? current.replaceAll('\\r\\n','\\n').replace(/\\n?$/, '\\n\\n') : ''
  if(!current.includes('marketplaces.specrune-local'))fs.writeFileSync(config,prefix+'[marketplaces.specrune-local]\\nsource_type = "local"\\nsource = '+JSON.stringify(source)+'\\n')
  out={marketplaceName:'specrune-local',installedRoot:source}
}else if(cmd==='marketplace' && key==='remove'){
  fs.writeFileSync(config,fs.readFileSync(config,'utf8').split('[marketplaces.specrune-local]')[0])
  out={marketplaceName:'specrune-local'}
}else{
  fs.rmSync(cache,{recursive:true,force:true})
  const current=fs.readFileSync(config,'utf8').split('[plugins."specrune@specrune-local"]')[0]
  fs.writeFileSync(config,current)
  if(cmd==='add'){
    const from=join(root,'specrune-marketplace/plugins/specrune')
    const version=JSON.parse(fs.readFileSync(join(from,'.codex-plugin/plugin.json'))).version
    fs.cpSync(from,join(cache,version),{recursive:true})
    fs.appendFileSync(config,'[plugins."'+key+'"]\\nenabled = true\\n')
    out={pluginId:key,version}
  }else if(cmd==='remove'){out={pluginId:key}}
  else process.exit(2)
}
const fail=join(root,'fail-'+cmd)
if(fs.existsSync(fail)){
  fs.appendFileSync(config,fs.readFileSync(fail))
  process.exit(3)
}
console.log(JSON.stringify(out))
`;

test("状态查询不依赖 Codex CLI，不写文件，拒绝额外事件", () =>
  fixture(({ get, root, hooks }) => {
    const noBinaries = get({ codex: undefined, cli: undefined, hooks: undefined });
    assert.equal(noBinaries.installed, false);
    noBinaries.uninstall();
    assert.throws(() => noBinaries.install(), /缺少共享/);
    const state = get({ codex: undefined });
    assert.equal(state.installed, false);
    assert.equal(state.incomplete, false);
    assert.throws(() => state.install(), /CLI/);
    assert.throws(() => get({ codex: "//fileserver/bin/codex" }).install(), /CLI/);
    assert.throws(() => get({ root: "//fileserver/profile" }), /CODEX_HOME/);
    assert.throws(() => get({ cli: "//fileserver/bin/specrune" }), /模板/);
    state.uninstall();
    hooks.hooks.PostToolUse = hooks.hooks.SessionStart;
    assert.throws(() => get(), /模板/);
    assert.equal(existsSync(root), false);
  }));

test("拒绝外部市场配置、路径链接和未受管目录", () =>
  fixture(({ get, root, config, source, dir }) => {
    write(config, '[marketplaces.specrune-local]\nsource_type = "local"\nsource = "/foreign"\n');
    assert.throws(() => get(), /同名插件市场/);
    write(config, '["marketplaces"."specrune-local"]\nsource_type = "local"\nsource = "/other"\n');
    assert.throws(() => get(), /同名插件市场/);
    write(config, 'marketplaces = { "specrune-local" = { source = "/foreign" } }\n');
    assert.throws(() => get(), /无法核对/);
    rmSync(config);
    mkdirSync(source);
    assert.throws(() => get(), /未受管理/);
    rmSync(source, { recursive: true });
    const target = join(dir, "elsewhere");
    mkdirSync(target);
    symlinkSync(target, join(root, "plugins"), "junction");
    assert.throws(() => get(), /路径不安全/);
    assert.deepEqual(readdirSync(target), []);
  }));

const userConfig = '[plugins."personal@elsewhere"]\nenabled = true\n';
function lifecycle({ get, root, config, cache, source, hooks, script }, codex) {
  if (!codex) write(script, shim);
  const options = codex ? { codex } : {};
  const plugin = () => get(options);
  write(config, userConfig);
  plugin().install();
  const original = plugin();
  assert.equal(pluginId, "specrune@specrune-local");
  assert.equal(original.installed, true);
  assert.equal(original.incomplete, false);
  assert.deepEqual(JSON.parse(readFileSync(original.path)), hooks);
  assert.deepEqual(readdirSync(join(source, "plugins/specrune")).sort(), [
    ".codex-plugin",
    "hooks",
  ]);
  const text = readFileSync(config, "utf8");
  assert.doesNotMatch(text, /trusted_hash/);
  original.install();
  assert.equal(readFileSync(config, "utf8"), text);
  const file = join(cache, "hooks/hooks.json");
  const old = readFileSync(file, "utf8");
  write(file, "user edit");
  assert.throws(() => original.uninstall(), /缓存已修改/);
  assert.equal(readFileSync(file, "utf8"), "user edit");
  rmSync(file);
  assert.equal(plugin().incomplete, true);
  plugin().install();
  assert.equal(readFileSync(file, "utf8"), old);
  write(
    config,
    readFileSync(config, "utf8").replace(
      /(\[plugins\."specrune@specrune-local"\]\s*enabled = )true/,
      "$1false",
    ),
  );
  assert.equal(plugin().incomplete, true);
  plugin().install();
  assert.equal(plugin().incomplete, false);
  write(original.path, "edited");
  assert.throws(() => original.install(), /文件已修改/);
  assert.throws(() => original.uninstall(), /文件已修改/);
  rmSync(original.path);
  plugin().install();
  options.version = "0.15.0";
  assert.equal(plugin().incomplete, true);
  plugin().install();
  assert.equal(plugin().incomplete, false);
  assert.equal(existsSync(cache), false);
  assert.ok(existsSync(join(dirname(cache), options.version, "hooks/hooks.json")));
  const detached = get({ ...options, cli: undefined, hooks: undefined });
  assert.equal(detached.installed, true);
  assert.equal(detached.incomplete, true);
  assert.throws(() => detached.install(), /缺少共享/);
  detached.uninstall();
  plugin().uninstall();
  assert.equal(plugin().installed, false);
  assert.equal(existsSync(source), false);
  assert.equal(readFileSync(config, "utf8").trim(), userConfig.trim());
  assert.ok(!readdirSync(root).some((name) => name.startsWith(".specrune-install-")));
}
test("原生插件安装、缺失修复、停用后重装、升级与卸载", { timeout: 30_000 }, () =>
  fixture((ctx) => lifecycle(ctx)),
);

test("首次注册失败时保留并发创建的配置", () =>
  fixture(({ get, root, config, script, cache, source }) => {
    write(script, shim);
    const edit = "\n[features]\nmulti_agent = true\n";
    write(join(root, "fail-marketplace"), edit);
    assert.throws(() => get().install(), /同时被修改.*config\.toml/);
    assert.ok(existsSync(config), "不应删除其他进程创建的 config.toml");
    assert.ok(readFileSync(config, "utf8").endsWith(edit));
    assert.equal(existsSync(source), false);
    assert.equal(existsSync(cache), false);
  }));

test("替换缓存后安装失败，保留并发配置并恢复插件", { timeout: 30_000 }, () =>
  fixture(({ get, root, config, script, cache }) => {
    write(script, shim);
    write(config, userConfig);
    get().install();
    const original = readFileSync(config, "utf8");
    const edit = '\n[plugins."other@provider"]\nenabled = false\n';
    write(join(root, "fail-add"), edit);
    assert.throws(() => get({ version: "0.15.1" }).install(), /同时被修改.*config\.toml/);
    assert.equal(readFileSync(config, "utf8"), original + edit);
    assert.equal(get().incomplete, false);
    assert.equal(existsSync(join(cache, "hooks/hooks.json")), true);
  }),
);

test("保留与受管插件同表的额外配置", () =>
  fixture(({ get, root, config, script }) => {
    write(script, shim);
    write(config, userConfig);
    const edit = 'custom_setting = "keep"\n';
    write(join(root, "fail-add"), edit);
    assert.throws(() => get().install(), /同时被修改.*config\.toml/);
    assert.ok(readFileSync(config, "utf8").endsWith(edit));
    const stage = readdirSync(root).find((name) => name.startsWith(".specrune-install-"));
    assert.equal(readFileSync(join(root, stage, "config.toml"), "utf8"), userConfig);
  }));

test("若仅 CLI 改写配置则按原字节恢复，包含 CRLF 与新增空行", { timeout: 30_000 }, () => {
  for (const original of [null, "", '# custom\r\nmodel = "local"']) {
    fixture(({ get, root, config, script }) => {
      write(script, shim);
      if (original !== null) write(config, original);
      write(join(root, "fail-marketplace"), "");
      assert.throws(() => get().install(), /操作失败/);
      assert.equal(existsSync(config) ? readFileSync(config, "utf8") : null, original);
    });
  }
});

test("CLI 失败后恢复原市场、缓存和无关配置", { timeout: 30_000 }, () =>
  fixture(({ get, config, root, script, source, cache }) => {
    write(script, shim);
    write(config, userConfig);
    const fail = join(root, "fail-add");
    write(fail, "");
    assert.throws(() => get().install(), /操作失败/);
    assert.equal(existsSync(source), false);
    assert.equal(existsSync(cache), false);
    assert.equal(readFileSync(config, "utf8"), userConfig);
    rmSync(fail);
    get().install();
    const installed = readFileSync(config, "utf8");
    write(fail, "");
    assert.throws(() => get({ version: "0.19.1" }).install(), /操作失败/);
    assert.equal(get().incomplete, false);
    assert.equal(readFileSync(config, "utf8"), installed);
    write(join(root, "fail-marketplace"), "");
    assert.throws(() => get().uninstall(), /操作失败/);
    assert.equal(readFileSync(config, "utf8"), installed);
    assert.equal(get().incomplete, false);
    assert.equal(existsSync(join(cache, "hooks/hooks.json")), true);
  }),
);

test("真实 Codex CLI 可发现并修复隔离的本地市场", { skip: !real, timeout: 30_000 }, () =>
  fixture((ctx) => lifecycle(ctx, real)),
);

test("受管表含额外配置时拒绝卸载，不丢失任何字段", () =>
  fixture(({ get, config, script }) => {
    write(script, shim);
    get().install();
    const installed = readFileSync(config, "utf8");
    for (const custom of [
      installed + 'custom = "keep"\n',
      installed.replace("source_type", 'custom = "keep"\nsource_type'),
      installed + '["plugins"."specrune@specrune-local".options]\nextra = true\n',
      installed + '[plugins."specrune@specrune-local".options]\nextra = true\n',
    ]) {
      write(config, custom);
      assert.throws(() => get().uninstall(), /额外配置/);
      assert.equal(readFileSync(config, "utf8"), custom);
    }
  }));

test("插件所有权清单被手动修改后拒绝接管", () =>
  fixture(({ get, source, script }) => {
    write(script, shim);
    get().install();
    const owner = join(source, ".specrune.json");
    const edited = readFileSync(owner, "utf8").replace("{", '{"mine":true,');
    write(owner, edited);
    assert.throws(() => get().install(), /清单/);
    assert.throws(() => get().uninstall(), /清单/);
    assert.equal(readFileSync(owner, "utf8"), edited);
  }));

test("CLI 操作期间并发改动的市场源不得被清除", () =>
  fixture(({ get, script }) => {
    const plugin = get();
    const edit = String.raw`
if (cmd==='add' || cmd==='remove') {
  fs.writeFileSync(join(root,'specrune-marketplace/plugins/specrune/hooks/hooks.json'),'my changes')
  if(cmd==='add') process.exit(1)
}
`;
    write(
      script,
      shim.replace("console.log(JSON.stringify(out))", edit + "console.log(JSON.stringify(out))"),
    );
    assert.throws(() => plugin.install(), /同时被修改/);
    assert.equal(readFileSync(plugin.path, "utf8"), "my changes");
  }));

test("真实 Codex 沿用带引号的父表，保留其他市场", { skip: !real, timeout: 30_000 }, () =>
  fixture(({ get, config }) => {
    const other = '["marketplaces"."other"]\nsource_type = "local"\nsource = "/other"\n';
    write(config, other);
    get({ codex: real }).install();
    assert.equal(get().incomplete, false);
    get({ codex: real }).uninstall();
    assert.equal(readFileSync(config, "utf8").trim(), other.trim());
  }));

test("CLI 新增的带引号表不会阻止失败回退", () =>
  fixture(({ get, config, root, script }) => {
    const original = '["marketplaces"."other"]\nsource = "/other"\nsource_type = "local"\n';
    write(config, original);
    const quoted = shim
      .replaceAll("[marketplaces.", '["marketplaces".')
      .replaceAll("[plugins.", '["plugins".');
    write(script, quoted);
    write(join(root, "fail-add"), "");
    assert.throws(() => get().install(), /操作失败/);
    assert.equal(readFileSync(config, "utf8"), original);
    assert.equal(get().installed, false);
  }));
