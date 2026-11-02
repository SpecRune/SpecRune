// CLI 定位链回归（node --test）。
//
// 只测环境变量档：npm 档与 DSH_HOME 档依赖真实目录布局，由 Go 侧安装测试
// 间接覆盖（产物文件清单）。这里守住顺序敏感的部分——SPECRUNE_BIN_APP 必须
// 压过 SPECRUNE_BIN，两者都没有时不能抛错。
import test from "node:test";
import assert from "node:assert/strict";
import { locateSpecruneBinary } from "./locate.js";

const withEnv = (vars, fn) => {
  const saved = {};
  for (const [k, v] of Object.entries(vars)) {
    saved[k] = process.env[k];
    if (v === undefined) delete process.env[k];
    else process.env[k] = v;
  }
  try {
    return fn();
  } finally {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete process.env[k];
      else process.env[k] = v;
    }
  }
};

test("SPECRUNE_BIN_APP 压过 SPECRUNE_BIN（壳形态第一优先级）", () => {
  const got = withEnv(
    { SPECRUNE_BIN_APP: "/app/Resources/specrune-bin", SPECRUNE_BIN: "/dev/specrune" },
    locateSpecruneBinary,
  );
  assert.equal(got, "/app/Resources/specrune-bin");
});

test("只有 SPECRUNE_BIN 时用它（开发期覆盖）", () => {
  const got = withEnv(
    { SPECRUNE_BIN_APP: undefined, SPECRUNE_BIN: "/dev/specrune" },
    locateSpecruneBinary,
  );
  assert.equal(got, "/dev/specrune");
});

test("都没有时回落到非空兜底，不抛错", () => {
  const got = withEnv(
    { SPECRUNE_BIN_APP: undefined, SPECRUNE_BIN: undefined, DSH_HOME: undefined },
    locateSpecruneBinary,
  );
  assert.equal(typeof got, "string");
  assert.ok(got.length > 0, "兜底值不能是空串");
  assert.ok(got === "specrune" || got === "specrune.exe" || got.includes("specrune"));
});

test("空白值不算设置（trim 后为空继续下一档）", () => {
  const got = withEnv(
    { SPECRUNE_BIN_APP: "   ", SPECRUNE_BIN: "/dev/specrune" },
    locateSpecruneBinary,
  );
  assert.equal(got, "/dev/specrune");
});
