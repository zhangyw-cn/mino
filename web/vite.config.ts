import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import path from "node:path";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  base: "/",
  root: path.resolve(__dirname),
  build: {
    manifest: true,
    outDir: path.resolve(__dirname, "../internal/ui/dist"),
    emptyOutDir: true,
    rollupOptions: {
      input: {
        main: path.resolve(__dirname, "index.html"),
        viewer: path.resolve(__dirname, "md/viewer.html"),
        llmSdk: path.resolve(__dirname, "src/llm/chat-global.ts"),
        httpSdk: path.resolve(__dirname, "src/http/http-global.ts"),
      },
      output: {
        entryFileNames(chunkInfo) {
          if (chunkInfo.name === "llmSdk") return "sdk/llm.js";
          if (chunkInfo.name === "httpSdk") return "sdk/http.js";
          return "assets/[name]-[hash].js";
        },
      },
    },
  },
  server: {
    proxy: {
      "/api": "http://127.0.0.1:52341",
      "/apps": "http://127.0.0.1:52341",
      "/icons": "http://127.0.0.1:52341",
      "/manifest.webmanifest": "http://127.0.0.1:52341",
    },
  },
});
