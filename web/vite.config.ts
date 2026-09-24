import { defineConfig } from "vite";

// 构建产物直接输出到 Go 模块的 webroot 目录，由 console 包通过
// `//go:embed all:webroot` 内嵌进守护进程二进制。
//
// base: "./" 让 index.html 里的资源走相对路径，这样无论看板被部署在
// 127.0.0.1:7717 的根路径还是子路径都能正确加载。
export default defineConfig({
  base: "./",
  build: {
    outDir: "../core/internal/console/webroot",
    emptyOutDir: true,
    target: "es2021",
    assetsInlineLimit: 0,
  },
});
