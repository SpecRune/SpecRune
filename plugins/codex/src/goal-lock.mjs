// req:codex-host#codex-native-plugin
import { spawnSync } from "node:child_process";
import { closeSync, constants, fstatSync, lstatSync, openSync } from "node:fs";
import { goalBinaryPath } from "./bundle.mjs";

// flock 绑定到打开的文件描述，而非加锁进程。把目录作为 fd 3 交给随包程序，
// 它退出后 Node 仍持有同一把锁，直到整个安装事务（包括回滚）结束。
export class GoalLocks {
  #files = new Map();

  acquire(path) {
    const binary = goalBinaryPath();
    if (!binary) return; // 不提供 Goal 的平台仍检查已有回执。
    if (!this.#files.has(path)) {
      if (!lstatSync(binary, { throwIfNoEntry: false })?.isFile())
        throw Error("无法取得 Goal 工作树锁，缺少受信的随包程序 " + binary);
      const fd = openSync(path, constants.O_RDONLY | constants.O_DIRECTORY | constants.O_NOFOLLOW);
      this.#files.set(path, fd);
      const result = spawnSync(binary, ["_install-lock"], {
        stdio: ["ignore", "pipe", "pipe", fd], encoding: "utf8", timeout: 10_000,
      });
      if (result.status !== 0 || result.stdout.trim() !== "locked") {
        const reason = result.error?.message || result.stderr?.trim() || "请核对随包的 Goal 程序";
        throw Error("无法取得 Goal 工作树锁，请稍后重试 " + path + "：" + reason);
      }
    }
    const held = fstatSync(this.#files.get(path), { bigint: true });
    const current = lstatSync(path, { bigint: true });
    if (held.dev !== current.dev || held.ino !== current.ino)
      throw Error("Goal 工作树锁目录已变化，请核对 " + path);
  }

  close() {
    for (const fd of this.#files.values()) closeSync(fd);
    this.#files.clear();
  }
}
