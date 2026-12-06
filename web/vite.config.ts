import path from "node:path";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

const rootDir = __dirname;

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      "@mote/core-foundation": path.resolve(rootDir, "packages/core/foundation/src/index.ts"),
      "@mote/core-persistence": path.resolve(rootDir, "packages/core/persistence/src/index.ts"),
      "@mote/core-navigation": path.resolve(rootDir, "packages/core/navigation/src/index.ts"),
      "@mote/core-design-system": path.resolve(rootDir, "packages/core/design-system/src/index.ts"),
      "@mote/app-desktop-ipc": path.resolve(rootDir, "packages/app/desktop-ipc/src/index.ts"),
      "@mote/domain": path.resolve(rootDir, "packages/domain/src/index.ts"),
      "@mote/app-shell": path.resolve(rootDir, "packages/app/shell/src/index.ts"),
      "@mote/aihub-core": path.resolve(rootDir, "packages/aihub/core/src/index.ts"),
      "@mote/aihub-usage": path.resolve(rootDir, "packages/aihub/usage/src/index.ts"),
      "@mote/aihub-instances": path.resolve(rootDir, "packages/aihub/instances/src/index.ts"),
      "@mote/aihub-automation": path.resolve(rootDir, "packages/aihub/automation/src/index.ts"),
      "@mote/aihub-transfer": path.resolve(rootDir, "packages/aihub/transfer/src/index.ts"),
      "@mote/aihub-workbench": path.resolve(rootDir, "packages/aihub/workbench/src/index.ts"),
      "@mote/feature-ai-overview-ui": path.resolve(rootDir, "packages/feature/ai-overview-ui/src/index.ts"),
      "@mote/feature-codex-ui": path.resolve(rootDir, "packages/feature/codex-ui/src/index.ts"),
      "@mote/feature-antigravity-ui": path.resolve(rootDir, "packages/feature/antigravity-ui/src/index.ts"),
      "@mote/feature-workbuddy-ui": path.resolve(rootDir, "packages/feature/workbuddy-ui/src/index.ts"),
      "@mote/feature-trae-ui": path.resolve(rootDir, "packages/feature/trae-ui/src/index.ts"),
      "@mote/feature-qoder-ui": path.resolve(rootDir, "packages/feature/qoder-ui/src/index.ts"),
      "@mote/feature-kiro-ui": path.resolve(rootDir, "packages/feature/kiro-ui/src/index.ts"),
      "@mote/feature-cursor-ui": path.resolve(rootDir, "packages/feature/cursor-ui/src/index.ts"),
      "@mote/feature-boundless-ui": path.resolve(rootDir, "packages/feature/boundless-ui/src/index.ts"),
      "@mote/feature-systools-ui": path.resolve(rootDir, "packages/feature/systools-ui/src/index.ts"),
      "@mote/feature-settings-ui": path.resolve(rootDir, "packages/feature/settings-ui/src/index.ts"),
      "@mote/feature-updater-ui": path.resolve(rootDir, "packages/feature/updater-ui/src/index.ts"),
      "@mote/desktop-app": path.resolve(rootDir, "packages/desktop-app/src/index.ts"),
    },
  },
  build: {
    reportCompressedSize: false,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes("node_modules/pinyin-pro")) return "vendor-pinyin";
          if (id.includes("node_modules/react") || id.includes("node_modules/scheduler")) return "vendor-react";
          if (id.includes("node_modules/lucide-react") || id.includes("node_modules/@dnd-kit")) return "vendor-ui";
          return undefined;
        },
      },
    },
  },
  server: {
    port: 5180,
    strictPort: true,
    proxy: {
      "/api": {
        target: "http://127.0.0.1:18180",
        changeOrigin: true,
      },
    },
  },
  test: {
    environment: "jsdom",
    globals: true,
    include: ["packages/**/__tests__/**/*.test.{ts,tsx}"],
  },
});
