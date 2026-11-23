#!/usr/bin/env python3
"""按 research/appendix-taxonomy.md §3 的 R0-R4 规则，逐节判定可搬字节。

输出：每份文件的 status / total / movable / 可搬节清单。
判定单位：`##` 节（含其下所有 ### 子节）。
"""
import glob
import json
import os
import re
import sys

ROOT = ".specrune/spec"

KEEP_FENCE = re.compile(r"^```assert\b", re.M)
RULE_WORDS = re.compile(
    r"必须|不得|禁止|一律|只有.{0,12}才|判据|不得|不能|应当|不允许|对应关系|约定为"
)
MOVE_WORDS = re.compile(
    r"背景|沿革|历史|来历|教训|为什么|缘由|实测|观测|权衡|取舍|往事|演进|变迁|注记|备注|"
    r"演示|举例|示例|例子|数据点|体积|统计|沿革"
)
AUTH_TABLE = re.compile(
    r"^\|\s*(命令|参数|子命令|字段|键|键名|退出码|环境变量|选项|flag|JSON|属性)\s*\|",
    re.M,
)
ANCHOR = re.compile(r"\{#([^}]+)\}")
HEAD2 = re.compile(r"^## (?!#)(.*)$")
HEADING_ANY = re.compile(r"^#{2,6} ")


def load(paths):
    texts = {}
    for p in paths:
        with open(p, encoding="utf-8") as f:
            texts[p] = f.read()
    return texts


def norm(name):
    return name[:-3] if name.endswith(".md") else name


def inbound_index(texts):
    """锚点 slug -> 引用它的文件集合。`req:` 里的文件名通常省略 `.md`，两边都归一后再比。"""
    idx = {}
    for p, t in texts.items():
        for m in re.finditer(r"req:([\w./-]+)#([\w.-]+)", t):
            idx.setdefault(norm(os.path.basename(m.group(1))), set()).add(m.group(2))
    return idx


def sections(text):
    """切 `##` 节：返回 [(heading_text, start_offset, end_offset)]。"""
    lines = text.splitlines(keepends=True)
    offsets = []
    off = 0
    for ln in lines:
        offsets.append(off)
        off += len(ln.encode("utf-8"))
    out = []
    cur = None
    for i, ln in enumerate(lines):
        if ln.startswith("## ") and not ln.startswith("### "):
            if cur:
                out.append((cur[0], cur[1], offsets[i]))
            cur = (ln[3:].strip(), offsets[i])
    if cur:
        out.append((cur[0], cur[1], len(text.encode("utf-8"))))
    return out


def classify(body, anchors, inbound):
    """返回 (decision, reason)。decision: keep|move"""
    if any(slug in inbound for slug in anchors):
        return "keep", "R1 锚点有入边"
    if KEEP_FENCE.search(body):
        return "keep", "R2a assert 围栏"
    if AUTH_TABLE.search(body):
        return "keep", "R2b 权威表"
    if RULE_WORDS.search(body):
        return "keep", "R2c 规则句"
    if MOVE_WORDS.search(body):
        return "move", "R3 说明段"
    return "keep", "R4 说不清"


def is_index(path):
    return os.path.basename(path) == "index.md"


def main():
    paths = sorted(glob.glob(f"{ROOT}/*.md") + glob.glob(f"{ROOT}/*/*.md"))
    texts = load(paths)
    inbound = inbound_index(texts)
    rows = []
    details = []
    for p in paths:
        t = texts[p]
        total = len(t.encode("utf-8"))
        if is_index(p):
            rows.append((p, total, 0, "skip", "R0 index.md 不加附录"))
            continue
        inbound = inbound_index(texts)
        mov, keep = 0, 0
        moved_sections = []
        for heading, start, end in sections(t):
            if start == 0:
                continue  # 首个 `##` 之前是文件头，不动
            body = t.encode("utf-8")[start:end].decode("utf-8")
            anchors = ANCHOR.findall(body)
            dec, why = classify(body, anchors, inbound)
            size = end - start
            if dec == "move":
                mov += size
                moved_sections.append((heading, size, why))
            else:
                keep += size
        status = "move" if mov >= 500 else ("none" if mov == 0 else "small")
        rows.append((p, total, mov, status, ""))
        if moved_sections:
            details.append((p, total, mov, moved_sections))

    rows.sort(key=lambda r: -r[2])
    tot = sum(r[1] for r in rows)
    totmov = sum(r[2] for r in rows)
    print(f"# 文件 {len(rows)} 份，合计 {tot} B，可搬 {totmov} B（{totmov*100/tot:.1f}%）\n")
    print("| 文件 | 现状 B | 可搬 B | 搬后 B | 判定 |")
    print("|---|---|---|---|---|")
    for p, total, mov, status, why in rows:
        if status in ("skip",):
            continue
        print(f"| `{p[len(ROOT)+1:]}` | {total} | {mov} | {total-mov} | {status} |")
    print("\n## 可搬节明细\n")
    for p, total, mov, secs in sorted(details, key=lambda d: -d[2]):
        if mov < 500:
            continue
        print(f"### `{p[len(ROOT)+1:]}`（{total} B，可搬 {mov} B）")
        for heading, size, why in secs:
            print(f"- {heading} — {size} B（{why}）")
        print()
    json.dump(
        [
            {"file": p, "total": total, "movable": mov, "status": status, "why": why}
            for p, total, mov, status, why in rows
        ],
        open("/tmp/plan.json", "w"),
        ensure_ascii=False,
    )


if __name__ == "__main__":
    sys.exit(main())
