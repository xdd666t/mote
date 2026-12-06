import path from "node:path";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

const rootDir = __dirname;

const WASM_EXCLUDE_DEPS = [
  "@jsquash/jpeg",
  "@jsquash/webp",
  "@jsquash/avif",
  "@jsquash/oxipng",
  "@jsquash/png",
  "@jsquash/resize",
  "@jsquash/jxl",
  "@jsquash/qoi",
  "libimagequant-wasm",
  "libheif-js",
  "@neslinesli93/qpdf-wasm",
];

export default defineConfig({
  plugins: [react()],
  assetsInclude: ["**/*.wasm", "**/*.bcmap"],
  worker: {
    format: "iife",
    rollupOptions: {
      output: {
        inlineDynamicImports: true,
      },
    },
  },
  optimizeDeps: {
    exclude: WASM_EXCLUDE_DEPS,
  },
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
      "@mote/aihub-platforms": path.resolve(rootDir, "packages/aihub/platforms/src/index.ts"),
      "@mote/feature-engines-ui": path.resolve(rootDir, "packages/feature/engines-ui/src/index.ts"),
      "@mote/feature-aihub-ui": path.resolve(rootDir, "packages/feature/aihub-ui/src/index.ts"),
      "@mote/feature-vision-ui": path.resolve(rootDir, "packages/feature/vision-ui/src/index.ts"),
      "@mote/feature-doc-ui": path.resolve(rootDir, "packages/feature/doc-ui/src/index.ts"),
      "@mote/feature-media-ui": path.resolve(rootDir, "packages/feature/media-ui/src/index.ts"),
      "@mote/feature-systools-ui": path.resolve(rootDir, "packages/feature/systools-ui/src/index.ts"),
      "@mote/feature-sysgeek-ui": path.resolve(rootDir, "packages/feature/sysgeek-ui/src/index.ts"),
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
          if (id.includes("node_modules/pdfjs-dist")) return "vendor-pdfjs";
          if (id.includes("node_modules/@cantoo/pdf-lib")) return "vendor-pdf-lib";
          if (id.includes("node_modules/@neslinesli93/qpdf-wasm")) return "vendor-qpdf";
          if (id.includes("node_modules/exceljs") || id.includes("node_modules/papaparse")) return "vendor-excel";
          if (id.includes("node_modules/marked") || id.includes("node_modules/dompurify")) {
            return "vendor-markdown";
          }
          if (
            id.includes("node_modules/docx-preview") ||
            id.includes("node_modules/docx/") ||
            id.includes("node_modules/mammoth") ||
            id.includes("node_modules/turndown")
          ) {
            return "vendor-word";
          }
          if (id.includes("node_modules/pptxgenjs")) return "vendor-ppt";
          if (id.includes("node_modules/fflate")) return "vendor-archive";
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
