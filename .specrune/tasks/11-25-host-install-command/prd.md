# 新增 host install 一键安装命令

## Goal

在 Go CLI 增加 specrune host install --adapter <opencode|pi|claude|codex|dsh>，内部完成宿主探测、按需 npm i -g 插件、调用安装器 install 与缺省 init，把三条命令收敛为一条；无 npm / CI / 非 TTY 时给出可复制的命令而非静默失败。

## Confirmed Facts

- TBD

## Requirements

- TBD

## Acceptance Criteria

- [ ] TBD

## Out of Scope

- TBD

## Open Questions

- TBD
