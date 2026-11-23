#!/usr/bin/env python3
"""把指定的 `##` / `###` 节搬到文件末尾的 `## 附录` 下。

用法：
  python3 move.py --list plan.json --root .specrune/spec --dry-run
  python3 move.py --list plan.json --root .specrune/spec --apply

plan.json 形状：{"<相对路径>": ["<节标题原文，含 {#anchor}", ...], ...}

约束（见 design.md 的「搬动的机械要求」）：
- 只认精确匹配的标题行（去掉 `#` 前缀后的原文），不模糊匹配，找不到即报错退出。
- 搬动块的标题层级整体平移：`##` → `###`，`###` 保持，子节随之平移；结果里不得出现 `#` / `##`。
- 锚点字符串原样保留、不复制。
- 附录追加在文件末尾，只有一个；正文里被移走的块按原位置删除，保留原有分隔线语义。
"""
import argparse
import json
import os
import re
import sys

HEAD = re.compile(r"^(#{1,6})[ \t]+(.*)$")
APPENDIX = "## 附录"
LEAD = "> 本节是来历、权衡与实测记录；判据与契约在正文，锚点位置未变。"


def heading(line):
    m = HEAD.match(line)
    if not m:
        return None
    return len(m.group(1)), m.group(2).rstrip("\n")


def split_blocks(lines):
    """返回 [(line_idx, level, title)]，只列 `#`/`##`/`###`。"""
    return [(i, *heading(line)) for i, line in enumerate(lines) if heading(line)]


def find_section(lines, title):
    for i, lvl, t in split_blocks(lines):
        if t == title:
            if lvl not in (2, 3):
                raise SystemExit(f"只搬 ## / ###，命中 {lvl} 级：{title}")
            return i, lvl
    raise SystemExit(f"找不到标题：{title}")


def section_end(lines, start, level):
    for i, lvl, _ in split_blocks(lines):
        if i > start and lvl <= level:
            return i
    return len(lines)


def shift(lines, delta):
    out = []
    for line in lines:
        h = heading(line)
        if h:
            lvl, t = h
            newlvl = min(6, max(3, lvl + delta))
            out.append("#" * newlvl + " " + t + ("\n" if line.endswith("\n") else ""))
        else:
            out.append(line)
    return out


def migrate(text, titles):
    lines = text.splitlines(keepends=True)
    # heading() 返回的是去掉 `#` 前缀后的标题文本，比较时不能带 "## "。
    if any(t.strip().lower() in ("附录", "appendix") for _, _, t in split_blocks(lines)):
        raise SystemExit("已有附录，需人工处理")
    moved = []
    spans = []
    for title in titles:
        i, lvl = find_section(lines, title)
        end = section_end(lines, i, lvl)
        spans.append((i, end, lvl))
    spans.sort()
    for (a, b, _), (c, _, _) in zip(spans, spans[1:]):
        if c < b:
            raise SystemExit(f"搬动区间重叠：行 {a}-{b} 与 {c}")
    # 从后往前切，避免下标偏移
    body = list(lines)
    for a, b, lvl in sorted(spans, reverse=True):
        block = lines[a:b]
        while block and not block[-1].strip():
            block = block[:-1]
        moved.insert(0, shift(block, 3 - max(lvl, 3)))
        del body[a:b]
    while body and not body[-1].strip():
        body.pop()
    out = "".join(body).rstrip("\n") + "\n\n" + APPENDIX + "\n\n" + LEAD + "\n\n"
    for block in moved:
        out += "".join(block).rstrip("\n") + "\n\n"
    return out.rstrip("\n") + "\n"


def verify(path, before, after):
    problems = []
    anc_before = set(re.findall(r"\{#([^}]+)\}", before))
    anc_after = re.findall(r"\{#([^}]+)\}", after)
    if not anc_before <= set(anc_after):
        problems.append(f"锚点丢失：{sorted(anc_before - set(anc_after))}")
    dup = {a for a in anc_after if anc_after.count(a) > 1}
    if dup:
        problems.append(f"锚点重复：{sorted(dup)}")
    parts = after.split("\n" + APPENDIX + "\n", 1)
    if len(parts) != 2:
        problems.append("附录不是恰好一个")
        return problems
    body, appendix = parts
    body = body + "\n"
    for line in appendix.splitlines():
        h = heading(line)
        if h and h[0] <= 2:
            problems.append(f"附录内出现 1-2 级标题：{line.strip()}")
    body_bytes, before_bytes = len(body.encode()), len(before.encode())
    if body_bytes >= before_bytes:
        problems.append(f"正文没有变小：{before_bytes} -> {body_bytes}")
    return problems


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--list", required=True)
    ap.add_argument("--root", default=".specrune/spec")
    ap.add_argument("--dry-run", action="store_true")
    ap.add_argument("--apply", action="store_true")
    args = ap.parse_args()
    plan = json.load(open(args.list, encoding="utf-8"))
    total_before = total_after = 0
    for rel, titles in plan.items():
        path = os.path.join(args.root, rel)
        before = open(path, encoding="utf-8").read()
        after = migrate(before, titles)
        problems = verify(path, before, after)
        b, a = len(before.encode()), len(after.encode())
        body = len(after.split(APPENDIX, 1)[0].encode())
        total_before += b
        total_after += body
        status = "OK" if not problems else "FAIL " + "; ".join(problems)
        print(f"{rel}: {b} -> {a} (正文 {body}, -{b - body}) {status}")
        if problems:
            sys.exit(1)
        if args.apply:
            open(path, "w", encoding="utf-8").write(after)
    print(f"合计 {total_before} -> {total_after} (-{total_before - total_after})")


if __name__ == "__main__":
    main()
