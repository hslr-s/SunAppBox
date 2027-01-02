import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";

export default defineConfig({
  plugins: [
    vue(),
    {
      name: "deny-framed-host",
      configureServer(server) {
        server.middlewares.use((req, res, next) => {
          // Dev HTML stays framed-denied; proxied /api and /run responses keep
          // the Go backend's framing policy (including allowed embed origins).
          if (
            req.url &&
            !req.url.startsWith("/run/") &&
            !req.url.startsWith("/api/")
          ) {
            res.setHeader("X-Frame-Options", "DENY");
            res.setHeader("Cross-Origin-Opener-Policy", "same-origin");
            res.setHeader(
              "Content-Security-Policy",
              "frame-ancestors 'none'; frame-src https: http:",
            );
          }
          next();
        });
      },
    },
  ],
  build: {
    assetsInlineLimit: 0,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (
            id.includes("/node_modules/@intlify/") ||
            id.includes("/node_modules/vue-i18n/")
          )
            return "i18n";
        },
      },
    },
  },
  server: {
    host: "127.0.0.1",
    strictPort: true,
    cors: false,
    proxy: {
      "^/run/": {
        target: process.env.APPBOX_API || "http://127.0.0.1:8300",
        changeOrigin: false,
      },
      "^/api/": process.env.APPBOX_API || "http://127.0.0.1:8300",
    },
  },
});
