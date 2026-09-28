import { defineConfig } from "vite";
import { readFileSync } from "node:fs";

// 构建产物直接输出到 Go 模块的 webroot 目录，由 console 包通过
// `//go:embed all:webroot` 内嵌进二进制。
//
// base: "./" 让 index.html 里的资源走相对路径，这样无论看板被部署在
// 127.0.0.1:7717 的根路径还是子路径都能正确加载。
const pkg = JSON.parse(readFileSync(new URL("./package.json", import.meta.url), "utf8")) as {
  version: string;
};

export default defineConfig({
  base: "./",
  define: {
    // 版本号进构建产物：页头显示的是这份前端产物的版本，不是某个进程的。
    APP_VERSION: JSON.stringify(process.env.SPECRUNE_VERSION || pkg.version),
  },
  build: {
    outDir: "../core/internal/console/webroot",
    emptyOutDir: true,
    target: "es2021",
    assetsInlineLimit: 0,
  },
});
