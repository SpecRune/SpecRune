// 快照差异：把两份注入块的「逐字节稳定性」问题摊开给使用者看。
//
// 守护进程已经把每次注入块落盘并记录了 sha256（Stable 字段），但看板要能
// 解释「两次注入之间到底改了什么」。这里用 LCS 做行级 diff——足够让人
// 一眼看出前缀缓存从哪一行开始失效，又不需要引入 diff 库（看板这类工具
// 最不需要的就是构建链依赖）。

export type DiffKind = "same" | "add" | "del";

export interface DiffRow {
  kind: DiffKind;
  text: string;
  // 仅在 add/del 行有意义：来自旧块的行号 / 来自新块的行号。
  oldLine?: number;
  newLine?: number;
}

export interface DiffResult {
  rows: DiffRow[];
  added: number;
  deleted: number;
  identical: boolean;
}

function lcsMatrix(a: string[], b: string[]): number[][] {
  const n = a.length;
  const m = b.length;
  const dp: number[][] = Array.from({ length: n + 1 }, () => new Array(m + 1).fill(0));
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      if (a[i] === b[j]) dp[i][j] = dp[i + 1][j + 1] + 1;
      else dp[i][j] = Math.max(dp[i + 1][j], dp[i][j + 1]);
    }
  }
  return dp;
}

export function diffLines(oldText: string, newText: string): DiffResult {
  const a = oldText.split("\n");
  const b = newText.split("\n");
  const dp = lcsMatrix(a, b);
  const rows: DiffRow[] = [];
  let i = 0;
  let j = 0;
  let added = 0;
  let deleted = 0;
  while (i < a.length && j < b.length) {
    if (a[i] === b[j]) {
      rows.push({ kind: "same", text: b[j], oldLine: i + 1, newLine: j + 1 });
      i++;
      j++;
    } else if (dp[i + 1][j] >= dp[i][j + 1]) {
      rows.push({ kind: "del", text: a[i], oldLine: i + 1 });
      deleted++;
      i++;
    } else {
      rows.push({ kind: "add", text: b[j], newLine: j + 1 });
      added++;
      j++;
    }
  }
  while (i < a.length) {
    rows.push({ kind: "del", text: a[i], oldLine: i + 1 });
    deleted++;
    i++;
  }
  while (j < b.length) {
    rows.push({ kind: "add", text: b[j], newLine: j + 1 });
    added++;
    j++;
  }
  return { rows, added, deleted, identical: added === 0 && deleted === 0 };
}
