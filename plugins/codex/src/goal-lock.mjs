// req:codex-host#codex-native-plugin
import { spawnSync } from "node:child_process";
import { closeSync, constants, fstatSync, lstatSync, openSync, realpathSync, statSync } from "node:fs";
import { isAbsolute, resolve } from "node:path";
import { supportsGoal } from "./bundle.mjs";

// flock 绑定到打开的文件描述，而非加锁进程。把目录作为 fd 3 交给共享 CLI，
// 它退出后 Node 仍持有同一把锁，直到整个安装事务（包括回滚）结束。
export class GoalLocks {
  #files = new Map();
  #cli;

  select(env, locate) {
    const explicit = env.SPECRUNE_BIN?.trim();
    if (explicit && (!isAbsolute(explicit) || !statSync(explicit, { throwIfNoEntry: false })?.isFile()))
      throw Error("无法取得 Goal 工作树锁，请检查 SPECRUNE_BIN 指定的 CLI 绝对路径 " + explicit);
    const cli = locate();
    if (!cli || !isAbsolute(cli) || (explicit && cli !== explicit))
      throw Error("无法取得 Goal 工作树锁，请安装共享 CLI（npm i -g specrune）或核对 SPECRUNE_BIN");
    // 清单记录规范化的绝对路径。普通 realpathSync 会先消去 ..，须让系统先解析目录链接。
    const normalized = resolve(cli);
    if (normalized !== cli && realpathSync.native(normalized) !== realpathSync.native(cli))
      throw Error("无法确认同一份 SpecRune CLI，请核对 " + cli);
    if (this.#cli && this.#cli !== normalized)
      throw Error("升级后共享 CLI 路径已变化，请核对 PATH 或 SPECRUNE_BIN：" + cli);
    this.#cli = normalized;
    // npm 可能已原地替换 CLI。复用仍持锁的描述符验证新版支持，不能先释放再重取。
    for (const [path, fd] of this.#files) this.#lock(path, fd);
    return normalized;
  }

  #lock(path, fd) {
    const result = spawnSync(this.#cli, ["goal", "_install-lock"], {
      stdio: ["ignore", "pipe", "pipe", fd], encoding: "utf8", timeout: 10_000,
    });
    if (result.status !== 0 || result.stdout.trim() !== "locked") {
      const reason = result.error?.message || result.stderr?.trim() || "CLI 未确认加锁";
      throw Error("无法取得 Goal 工作树锁，请核对工作树 " + path + " 和 CLI 的 Goal 支持 " + this.#cli + "：" + reason +
        "。若旧版不支持加锁，请先完成或恢复活动 Goal，再手动升级共享 CLI。");
    }
  }

  acquire(path) {
    if (!supportsGoal()) return; // 不提供 Goal 的平台仍检查已有回执。
    if (!this.#cli) throw Error("缺少取得 Goal 工作树锁的 SpecRune CLI");
    if (!this.#files.has(path)) {
      const fd = openSync(path, constants.O_RDONLY | constants.O_DIRECTORY | constants.O_NOFOLLOW);
      try {
        this.#lock(path, fd);
        this.#files.set(path, fd);
      } catch (error) {
        closeSync(fd);
        throw error;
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
