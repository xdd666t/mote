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
	mustWriteFile(t, filepath.Join(pkgs, "feature", "boundless-ui", "src", "bad.ts"), `
import { ShellPage } from "@mote/app-shell";
import { x } from "@mote/feature-systools-ui/src/secret";
import { y } from "../../../systools-ui/src/leak";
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
import { BoundlessToolboxSection } from '@mote/feature-boundless-ui';
void React; void toast; void Dialog; void useQuery; void createStore; void BoundlessToolboxSection;
`)

	// 3. core 向上依赖 domain
	mustWriteFile(t, filepath.Join(pkgs, "core", "foundation", "src", "bad_core.ts"), `
import type { AppSettings } from "@mote/domain";
export type Bad = AppSettings;
`)

	// 4. 存量超标文件继续增长 -> 棘轮阻断
	mustWriteFile(t, filepath.Join(pkgs, "feature", "aihub-ui", "src", "legacy.ts"), strings.Repeat("export const a = 1;\n", 17))

	// 5. 启用 exports 边界的包导入未声明 npm 幽灵依赖 -> 阻断
	mustWriteFile(t, filepath.Join(pkgs, "feature", "systools-ui", "package.json"), `{
  "name": "@mote/feature-systools-ui",
  "exports": { ".": "./src/index.ts" },
  "dependencies": { "@mote/core-foundation": "workspace:*" }
}`)
	mustWriteFile(t, filepath.Join(pkgs, "feature", "systools-ui", "src", "ghost.ts"), `
import ghost from "ghost-undeclared-lib";
export const g = ghost;
`)

	errs := checkWebBoundaries(repoRoot, pkgs)
	joined := strings.Join(errs, "\n")
	for _, want := range []string{
		"feature/* 禁止反向依赖壳层",
		"禁止绕过 index.ts 深层穿透导入内部路径",
		"禁止引入已清退的 fe-smart-dialog",
		"禁止绕过 @mote/core-design-system 直连底层 UI 基元 (feature/boundless-ui/src/bad.ts -> @radix-ui/react-popover)",
		"禁止绕过 @mote/core-design-system 直连底层 UI 基元 (feature/boundless-ui/src/bad.ts -> sonner)",
		"禁止相对路径越狱跨包导入",
		"禁止前端 feature 跨包直连",
		"禁止工坊 boundless-ui 跨模块调用 aihub.* RPC/事件",
		"domain 包禁止导入 UI/React 框架依赖 (domain/src/bad_domain.ts -> react)",
		"domain 包禁止导入 UI/React 框架依赖 (domain/src/bad_domain.ts -> sonner)",
		"domain 包禁止导入 UI/React 框架依赖 (domain/src/bad_domain.ts -> @radix-ui/react-dialog)",
		"domain 包禁止导入 UI/React 框架依赖 (domain/src/bad_domain.ts -> @tanstack/react-query)",
		"domain 包禁止向上依赖",
		"core/* 禁止向上依赖",
		"Web 单文件超行数上限 (17 > 15)",
		"禁止幽灵依赖：包 feature/systools-ui 的 package.json 未声明 ghost-undeclared-lib",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected Web violation containing %q, got:\n%s", want, joined)
		}
	}
}

func TestScopeBoundariesAndPerFeatureGenerationIsolation(t *testing.T) {
	// 1. 合法范围放行
	okErrs := CheckScopeForPaths("boundless", []string{
		"backend/internal/feature/boundless/rpc_module.go",
		"web/packages/feature/boundless-ui/src/generated/rpcContract.ts",
		"web/packages/feature/boundless-ui/src/index.ts",
	})
	if len(okErrs) != 0 {
		t.Fatalf("expected valid boundless scope to pass, got: %v", okErrs)
	}

	// 2. 越界修改其他工坊或共享底座必须阻断
	badErrs := CheckScopeForPaths("boundless", []string{
		"backend/internal/feature/boundless/runtime.go",
		"backend/internal/feature/systools/runtime.go",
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
		"web/packages/feature/codex-ui/src/CodexPage.tsx",
	})
	if len(platErrs) != 1 || !strings.Contains(platErrs[0], "codex-ui") {
		t.Fatalf("expected 1 platform scope violation for codex-ui, got: %v", platErrs)
	}

	// 4. --feature boundless 定向生成契约：仅生成 boundless-ui 文件，0 共享文件被触碰
	tmpRepo := t.TempDir()
	written, err := GenerateRPCContracts(tmpRepo, "boundless")
	if err != nil {
		t.Fatalf("GenerateRPCContracts(--feature boundless) failed: %v", err)
	}
	if len(written) != 1 || !strings.HasSuffix(filepath.ToSlash(written[0]), "web/packages/feature/boundless-ui/src/generated/rpcContract.ts") {
		t.Fatalf("expected only boundless rpcContract.ts to be generated, got: %v", written)
	}
	if fileExists(coreRPCContractPath(tmpRepo)) {
		t.Fatal("scoped --feature generation must not touch shared RpcContractMap.ts")
	}
}

func TestAIHubInternalSubpackageDAGAndSubScopes(t *testing.T) {
	// 1. Go 内部子包 DAG 拦截：provider 横向互引、usage 依赖 store、model 反向依赖 hostenv、子包反向依赖根门面
	goRoot := t.TempDir()
	mustWriteFile(t, filepath.Join(goRoot, "feature", "aihub", "providers", "codex", "bad_peer.go"), `package codex
import _ "mote/backend/internal/feature/aihub/providers/antigravity"
`)
	mustWriteFile(t, filepath.Join(goRoot, "feature", "aihub", "usage", "bad_store.go"), `package usage
import _ "mote/backend/internal/feature/aihub/store"
`)
	mustWriteFile(t, filepath.Join(goRoot, "feature", "aihub", "model", "bad_up.go"), `package model
import _ "mote/backend/internal/feature/aihub/hostenv"
`)
	mustWriteFile(t, filepath.Join(goRoot, "feature", "aihub", "tray", "bad_facade.go"), `package tray
import _ "mote/backend/internal/feature/aihub"
`)
	// 合法边不应报错
	mustWriteFile(t, filepath.Join(goRoot, "feature", "aihub", "providers", "codex", "ok.go"), `package codex
import _ "mote/backend/internal/feature/aihub/model"
import _ "mote/backend/internal/feature/aihub/oauth"
`)
	mustWriteFile(t, filepath.Join(goRoot, "feature", "aihub", "automation", "ok.go"), `package automation
import _ "mote/backend/internal/feature/aihub/usage"
import _ "mote/backend/internal/feature/aihub/providers/registry"
`)

	goErrs := checkGoBoundariesAndLineCaps(goRoot)
	goJoined := strings.Join(goErrs, "\n")
	for _, want := range []string{
		"禁止 aihub 平台驱动横向互引",
		"违反 aihub 内部子包分层 DAG (feature/aihub/usage/bad_store.go [usage] -> mote/backend/internal/feature/aihub/store [store])",
		"违反 aihub 内部子包分层 DAG (feature/aihub/model/bad_up.go [model] -> mote/backend/internal/feature/aihub/hostenv [hostenv])",
		"aihub 子包禁止反向导入根门面",
	} {
		if !strings.Contains(goJoined, want) {
			t.Fatalf("expected AIHub Go DAG violation %q, got:\n%s", want, goJoined)
		}
	}
	if len(goErrs) != 4 {
		t.Fatalf("expected exactly 4 Go DAG violations, got %d:\n%s", len(goErrs), goJoined)
	}

	// 2. Web 前端 packages/aihub/* 子包 DAG 与外部越界拦截
	webRepo := t.TempDir()
	pkgs := filepath.Join(webRepo, "web", "packages")
	mustWriteFile(t, filepath.Join(pkgs, "desktop-app", "package.json"), `{"name":"@mote/desktop-app"}`)
	mustWriteFile(t, filepath.Join(pkgs, "aihub", "usage", "src", "bad.ts"), `
import { x } from "@mote/aihub-instances";
import { y } from "@mote/feature-codex-ui";
export const badCall = (backend: any) => backend.call("vision.upscale", {});
void x; void y;
`)
	mustWriteFile(t, filepath.Join(pkgs, "feature", "vision-ui", "src", "leak_aihub.ts"), `
import { z } from "@mote/aihub-core";
void z;
`)
	mustWriteFile(t, filepath.Join(pkgs, "aihub", "workbench", "src", "ok.ts"), `
import { a } from "@mote/aihub-core";
import { b } from "@mote/aihub-usage";
export const ok = (backend: any) => backend.call("aihub.snapshot", {});
void a; void b;
`)
	mustWriteFile(t, filepath.Join(pkgs, "feature", "codex-ui", "src", "ok.ts"), `
import { a } from "@mote/aihub-core";
import { b } from "@mote/aihub-workbench";
export const ok = (backend: any) => backend.call("aihub.snapshot", {});
void a; void b;
`)

	webErrs := checkWebBoundaries(webRepo, pkgs)
	webJoined := strings.Join(webErrs, "\n")
	for _, want := range []string{
		"违反前端 aihub/* 子包单向 DAG (aihub/usage/src/bad.ts -> @mote/aihub-instances)",
		"aihub/* 禁止反向依赖壳层或 feature/* (aihub/usage/src/bad.ts -> @mote/feature-codex-ui)",
		"禁止 aihub/usage 跨模块调用 vision.* RPC/事件",
		"禁止越界导入 AIHub 内部子包 (feature/vision-ui/src/leak_aihub.ts -> @mote/aihub-core)",
	} {
		if !strings.Contains(webJoined, want) {
			t.Fatalf("expected AIHub Web DAG violation %q, got:\n%s", want, webJoined)
		}
	}

	// 3. 子作用域 --scope aihub:<subscope> 与 platform 保护校验
	if errs := CheckScopeForPaths("aihub:usage", []string{
		"backend/internal/feature/aihub/usage/service.go",
		"web/packages/aihub/usage/src/index.ts",
	}); len(errs) != 0 {
		t.Fatalf("expected valid aihub:usage scope to pass, got: %v", errs)
	}
	if errs := CheckScopeForPaths("aihub:usage", []string{
		"backend/internal/feature/aihub/providers/codex/local.go",
		"web/packages/aihub/instances/src/index.ts",
	}); len(errs) != 2 {
		t.Fatalf("expected 2 violations for aihub:usage escape, got: %v", errs)
	}
	if errs := CheckScopeForPaths("aihub:provider-codex", []string{
		"backend/internal/feature/aihub/providers/codex/oauth.go",
		"web/packages/feature/codex-ui/src/CodexAccountCard.tsx",
		"backend/internal/feature/aihub/providers/cursor/oauth.go",
	}); len(errs) != 1 || !strings.Contains(errs[0], "cursor") {
		t.Fatalf("expected 1 violation for provider-codex escaping to cursor, got: %v", errs)
	}
	if errs := CheckScopeForPaths("platform", []string{
		"web/packages/aihub/core/src/index.ts",
	}); len(errs) != 1 {
		t.Fatalf("expected platform scope to block web/packages/aihub/*, got: %v", errs)
	}
}

func TestTailwindContentCoverageGuard(t *testing.T) {
	repo := t.TempDir()
	pkgs := filepath.Join(repo, "web", "packages")
	mustWriteFile(t, filepath.Join(pkgs, "desktop-app", "package.json"), `{"name":"@mote/desktop-app"}`)
	mustWriteFile(t, filepath.Join(repo, "web", "tailwind.config.ts"), `export default {
  content: [
    "./packages/{core,app,feature}/*/src/**/*.{ts,tsx}",
    "./packages/{domain,desktop-app}/src/**/*.{ts,tsx}",
  ],
};`)
	mustWriteFile(t, filepath.Join(pkgs, "aihub", "usage", "src", "Widget.tsx"), `export const Widget = () => <div className="gap-[3px]" />;`)
	mustWriteFile(t, filepath.Join(pkgs, "feature", "aihub-ui", "src", "Ok.tsx"), `export const Ok = () => <div />;`)

	errs := checkWebBoundaries(repo, pkgs)
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "web/tailwind.config.ts 的 content 未覆盖组件包 aihub/usage") {
		t.Fatalf("expected missing tailwind coverage error for aihub/usage, got:\n%s", joined)
	}

	mustWriteFile(t, filepath.Join(repo, "web", "tailwind.config.ts"), `export default {
  content: [
    "./packages/{core,app,aihub,feature}/*/src/**/*.{ts,tsx}",
    "./packages/{domain,desktop-app}/src/**/*.{ts,tsx}",
  ],
};`)
	if errs = checkWebBoundaries(repo, pkgs); len(errs) != 0 {
		t.Fatalf("expected zero errors after adding aihub to tailwind content, got:\n%s", strings.Join(errs, "\n"))
	}
}
