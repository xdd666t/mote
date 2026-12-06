package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write failed: %v", err)
	}
}

func TestGoBoundariesCatchAllLayeredViolations(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "feature", "vision", "bad_app.go"), `package vision
import _ "mote/backend/internal/app/desktopipc"
`)
	mustWriteFile(t, filepath.Join(root, "feature", "doc", "bad_peer.go"), `package doc
import _ "mote/backend/internal/feature/vision"
`)
	mustWriteFile(t, filepath.Join(root, "app", "desktopipc", "bad_feat.go"), `package desktopipc
import _ "mote/backend/internal/feature/doc"
`)
	mustWriteFile(t, filepath.Join(root, "app", "background", "bad_host.go"), `package background
import _ "mote/backend/internal/desktophost"
`)
	mustWriteFile(t, filepath.Join(root, "core", "persistence", "leak.go"), `package persistence
const leakedKey = "aihub.sort_by"
`)
	mustWriteFile(t, filepath.Join(root, "desktophost", "bad_feat.go"), `package desktophost
import _ "mote/backend/internal/feature/aihub"
`)

	errs := checkGoBoundariesAndLineCaps(root)
	joined := strings.Join(errs, "\n")
	for _, want := range []string{
		"feature/ 禁止反向依赖 app/ 装配层",
		"禁止 feature 横向互引",
		"app/desktopipc 禁止依赖 feature 或 desktophost",
		"app/background 禁止依赖 desktophost 或 mygo",
		"core/persistence 禁止硬编码业务工坊轨迹键",
		"desktophost/ 禁止直接依赖 feature/*",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected Go violation containing %q, got:\n%s", want, joined)
		}
	}
}

func TestWebBoundariesCatchAllEscapeAndIsolationViolations(t *testing.T) {
	repoRoot := t.TempDir()
	pkgs := filepath.Join(repoRoot, "web", "packages")
	mustWriteFile(t, filepath.Join(pkgs, "desktop-app", "package.json"), `{"name":"@mote/desktop-app"}`)
	mustWriteFile(t, filepath.Join(repoRoot, ".arch-line-baseline.json"), `{
  "maxWebLines": 10,
  "legacyAllowances": {
    "web/packages/feature/aihub-ui/src/legacy.ts": 15
  }
}`)

	// 1. feature 反向导入 app-shell + 深层穿透 + 相对路径越狱 + 动态 import 跨包 + 跨工坊 RPC + 已清退 fe-smart-dialog + 绕过 design-system 直连 radix/sonner
	mustWriteFile(t, filepath.Join(pkgs, "feature", "vision-ui", "src", "bad.ts"), `
import { ShellPage } from "@mote/app-shell";
import { x } from "@mote/feature-doc-ui/src/secret";
import { y } from "../../../doc-ui/src/leak";
import { SmartDialog } from "fe-smart-dialog/react";
import * as Popover from "@radix-ui/react-popover";
import { toast } from "sonner";
const z = () => import("@mote/feature-aihub-ui");
export const callOther = (backend: any) => backend.call("aihub.snapshot", {});
void ShellPage; void x; void y; void z; void SmartDialog; void Popover; void toast;
`)

	// 2. domain 单引号导入 react / sonner / radix / react-query 与导入 feature（允许 zustand/vanilla 无头状态）
	mustWriteFile(t, filepath.Join(pkgs, "domain", "src", "bad_domain.ts"), `
import React from 'react';
import { toast } from 'sonner';
import * as Dialog from '@radix-ui/react-dialog';
import { useQuery } from '@tanstack/react-query';
import { createStore } from 'zustand/vanilla';
import { VisionPage } from '@mote/feature-vision-ui';
void React; void toast; void Dialog; void useQuery; void createStore; void VisionPage;
`)

	// 3. core 向上依赖 domain
	mustWriteFile(t, filepath.Join(pkgs, "core", "foundation", "src", "bad_core.ts"), `
import type { JobRecord } from "@mote/domain";
export type Bad = JobRecord;
`)

	// 4. 存量超标文件继续增长 -> 棘轮阻断
	mustWriteFile(t, filepath.Join(pkgs, "feature", "aihub-ui", "src", "legacy.ts"), strings.Repeat("export const a = 1;\n", 17))

	// 5. 启用 exports 边界的包导入未声明 npm 幽灵依赖 -> 阻断
	mustWriteFile(t, filepath.Join(pkgs, "feature", "doc-ui", "package.json"), `{
  "name": "@mote/feature-doc-ui",
  "exports": { ".": "./src/index.ts" },
  "dependencies": { "@mote/core-foundation": "workspace:*" }
}`)
	mustWriteFile(t, filepath.Join(pkgs, "feature", "doc-ui", "src", "ghost.ts"), `
import ghost from "ghost-undeclared-lib";
export const g = ghost;
`)

	errs := checkWebBoundaries(repoRoot, pkgs)
	joined := strings.Join(errs, "\n")
	for _, want := range []string{
		"feature/* 禁止反向依赖壳层",
		"禁止绕过 index.ts 深层穿透导入内部路径",
		"禁止引入已清退的 fe-smart-dialog",
		"禁止绕过 @mote/core-design-system 直连底层 UI 基元 (feature/vision-ui/src/bad.ts -> @radix-ui/react-popover)",
		"禁止绕过 @mote/core-design-system 直连底层 UI 基元 (feature/vision-ui/src/bad.ts -> sonner)",
		"禁止相对路径越狱跨包导入",
		"禁止前端 feature 跨包直连",
		"禁止工坊 vision-ui 跨模块调用 aihub.* RPC/事件",
		"domain 包禁止导入 UI/React 框架依赖 (domain/src/bad_domain.ts -> react)",
		"domain 包禁止导入 UI/React 框架依赖 (domain/src/bad_domain.ts -> sonner)",
		"domain 包禁止导入 UI/React 框架依赖 (domain/src/bad_domain.ts -> @radix-ui/react-dialog)",
		"domain 包禁止导入 UI/React 框架依赖 (domain/src/bad_domain.ts -> @tanstack/react-query)",
		"domain 包禁止向上依赖",
		"core/* 禁止向上依赖",
		"Web 单文件超行数上限 (17 > 15)",
		"禁止幽灵依赖：包 feature/doc-ui 的 package.json 未声明 ghost-undeclared-lib",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected Web violation containing %q, got:\n%s", want, joined)
		}
	}
}

func TestScopeBoundariesAndPerFeatureGenerationIsolation(t *testing.T) {
	// 1. 合法范围放行
	okErrs := CheckScopeForPaths("vision", []string{
		"backend/internal/feature/vision/rpc_module.go",
		"web/packages/feature/vision-ui/src/generated/rpcContract.ts",
		"web/packages/feature/vision-ui/src/manifest.tsx",
	})
	if len(okErrs) != 0 {
		t.Fatalf("expected valid vision scope to pass, got: %v", okErrs)
	}

	// 2. 越界修改其他工坊或共享底座必须阻断
	badErrs := CheckScopeForPaths("vision", []string{
		"backend/internal/feature/vision/runtime.go",
		"backend/internal/feature/doc/pdf.go",
		"backend/internal/core/persistence/sqlite.go",
		"web/packages/app/shell/src/ShellPage.tsx",
		"web/package.json",
	})
	if len(badErrs) != 4 {
		t.Fatalf("expected 4 scope violations, got %d: %v", len(badErrs), badErrs)
	}

	// 3. platform scope 禁止触碰业务工坊内部实现
	platErrs := CheckScopeForPaths("platform", []string{
		"backend/internal/core/contract/module.go",
		"web/packages/app/shell/src/ShellPage.tsx",
		"web/packages/feature/aihub-ui/src/AIHubPage.tsx",
	})
	if len(platErrs) != 1 || !strings.Contains(platErrs[0], "aihub-ui") {
		t.Fatalf("expected 1 platform scope violation for aihub-ui, got: %v", platErrs)
	}

	// 4. --feature vision 定向生成契约：仅生成 vision-ui 文件，0 共享文件被触碰
	tmpRepo := t.TempDir()
	written, err := GenerateRPCContracts(tmpRepo, "vision")
	if err != nil {
		t.Fatalf("GenerateRPCContracts(--feature vision) failed: %v", err)
	}
	if len(written) != 1 || !strings.HasSuffix(filepath.ToSlash(written[0]), "web/packages/feature/vision-ui/src/generated/rpcContract.ts") {
		t.Fatalf("expected only vision rpcContract.ts to be generated, got: %v", written)
	}
	if fileExists(coreRPCContractPath(tmpRepo)) {
		t.Fatal("scoped --feature generation must not touch shared RpcContractMap.ts")
	}
}
