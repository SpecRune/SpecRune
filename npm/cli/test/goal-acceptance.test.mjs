import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { acceptanceCriteria } from "../lib/goal-review.mjs";

const fixture = new URL("../../../core/internal/specrune/testdata/goal-acceptance.json", import.meta.url);
for (const { name, prd, count } of JSON.parse(readFileSync(fixture, "utf8"))) {
  test("Goal 与 task start 的验收项计数一致 " + name, () => {
    assert.equal(acceptanceCriteria(prd).length, count);
    assert.equal(acceptanceCriteria(prd, { includeContinuations: true }).length, count);
  });
}
