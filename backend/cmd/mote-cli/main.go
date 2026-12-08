package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"mote/backend/internal/cli"
)

func main() {
	os.Exit(execute(os.Args[1:]))
}

func execute(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printUsage()
		return 0
	}

	// 用户态自动化与本机 MCP 命令（无需位于源码仓库内）
	switch args[0] {
	case "doctor":
		return cli.RunDoctorCommand(args[1:], os.Stdout, os.Stderr)
	case "account":
		return cli.RunAccountCommand(args[1:], os.Stdout, os.Stderr)
	case "mcp":
		return cli.RunMCPCommand(args[1:], os.Stdin, os.Stdout, os.Stderr)
	}

	if len(args) < 2 {
		fmt.Fprintf(os.Stderr, "[mote-cli] 缺少子命令，当前参数: %v\n", args)
		printUsage()
		return 2
	}

	group, sub := args[0], args[1]
	subArgs := args[2:]
	if group == "release" && sub == "ship" {
		subArgs = normalizeShipCompatArgs(subArgs)
	}
	valFlags := map[string]bool{
		"repo-root":      true,
		"root":           true,
		"feature":        true,
		"scope":          true,
		"base":           true,
		"version":        true,
		"tag":            true,
		"release-name":   true,
		"repo-owner":     true,
		"repo-name":      true,
		"token":          true,
		"installer-path": true,
		"notes":          true,
		"compression":    true,
		"arch":           true,
		"archs":          true,
		"target":         true,
		"targets":        true,
		"dir":            true,
		"out":            true,
		"out-dir":        true,
		"ref":            true,
		"release-id":     true,
		"upload-url":     true,
		"checksums":      true,
		"checksums-out":  true,
		"manifest-dir":   true,
		"expected-count": true,
		"concurrency":    true,
		"github-output":  true,
	}
	flags := cli.ParseArgsFlexible(subArgs, valFlags)

	repoRoot, err := cli.FindRepoRoot(flags.Strings["repo-root"])
	if err != nil {
		fmt.Fprintf(os.Stderr, "[mote-cli] %v\n", err)
		return 1
	}

	switch group + ":" + sub {
	case "arch:gen-rpc":
		written, genErr := cli.GenerateRPCContracts(repoRoot, flags.Strings["feature"])
		if genErr != nil {
			fmt.Fprintf(os.Stderr, "[arch gen-rpc] 失败: %v\n", genErr)
			return 1
		}
		fmt.Printf("[arch gen-rpc] 已同步生成 %d 份 RPC 契约文件\n", len(written))
		return 0
	case "arch:gen-trace":
		written, genErr := cli.GenerateTraceContracts(repoRoot, flags.Strings["feature"])
		if genErr != nil {
			fmt.Fprintf(os.Stderr, "[arch gen-trace] 失败: %v\n", genErr)
			return 1
		}
		fmt.Printf("[arch gen-trace] 已同步生成 %d 份 OperationTrace 契约文件\n", len(written))
		return 0
	case "arch:gen-contracts":
		rpcFiles, genErr := cli.GenerateRPCContracts(repoRoot, flags.Strings["feature"])
		if genErr != nil {
			fmt.Fprintf(os.Stderr, "[arch gen-contracts] RPC 生成失败: %v\n", genErr)
			return 1
		}
		traceFiles, genErr := cli.GenerateTraceContracts(repoRoot, flags.Strings["feature"])
		if genErr != nil {
			fmt.Fprintf(os.Stderr, "[arch gen-contracts] Trace 生成失败: %v\n", genErr)
			return 1
		}
		fmt.Printf("[arch gen-contracts] 已同步生成 %d 份 RPC 契约与 %d 份 OperationTrace 契约\n", len(rpcFiles), len(traceFiles))
		return 0
	case "arch:check":
		return cli.RunArchCheckWithOptions(repoRoot, cli.ArchCheckOptions{
			Scope: flags.Strings["scope"],
			Base:  flags.Strings["base"],
		})
	case "arch:test-feature":
		target := flags.Strings["feature"]
		if target == "" && len(flags.Positionals) > 0 {
			target = flags.Positionals[0]
		}
		return cli.RunTestFeature(repoRoot, target)

	case "changelog:next-version":
		return cli.PrintNextVersion(repoRoot)
	case "changelog:add":
		return cli.RecordChangelogEntries(repoRoot, flags.Positionals)
	case "changelog:bump":
		_, code := cli.BumpReleaseVersion(repoRoot, flags.Strings["notes"])
		return code
	case "changelog:check":
		return cli.ValidateChangelogConsistency(repoRoot)
	case "changelog:normalize":
		return cli.NormalizeChangelogCommand(repoRoot)

	case "windows:generate-icon":
		return cli.GenerateAppIcon(repoRoot)
	case "windows:stop-processes":
		return cli.StopMoteProcesses(flags.Strings["root"])
	case "windows:build-exe":
		return cli.BuildWindowsExeWithOptions(repoRoot, cli.WindowsBuildOptions{
			SkipTests:   flags.Bools["skip-tests"],
			SkipWeb:     flags.Bools["skip-web"],
			SkipBuild:   flags.Bools["skip-build"],
			ForceWeb:    flags.Bools["force-web"] || flags.Bools["no-cache"],
			Compression: flags.Strings["compression"],
		})
	case "windows:build-installer":
		return cli.BuildWindowsInstaller(repoRoot, cli.WindowsBuildOptions{
			SkipTests:   flags.Bools["skip-tests"],
			SkipWeb:     flags.Bools["skip-web"],
			SkipBuild:   flags.Bools["skip-build"],
			ForceWeb:    flags.Bools["force-web"] || flags.Bools["no-cache"],
			Compression: flags.Strings["compression"],
		})
	case "windows:build-portable":
		return cli.BuildWindowsPortable(repoRoot, cli.WindowsBuildOptions{
			SkipTests:   flags.Bools["skip-tests"],
			SkipWeb:     flags.Bools["skip-web"],
			SkipBuild:   flags.Bools["skip-build"],
			ForceWeb:    flags.Bools["force-web"] || flags.Bools["no-cache"],
			Compression: flags.Strings["compression"],
		}, flags.Bools["skip-build"])
	case "windows:package-all":
		return cli.PackageWindowsAllCommand(
			repoRoot,
			flags.Strings["version"],
			flags.Strings["compression"],
			flags.Bools["force-update"],
			flags.Bools["skip-web"],
			flags.Bools["skip-build"],
			flags.Bools["skip-tests"],
		)

	case "macos:build-app":
		return cli.BuildMacOSApp(repoRoot, cli.UnixBuildOptions{
			Arch:      flags.Strings["arch"],
			SkipWeb:   flags.Bools["skip-web"],
			SkipBuild: flags.Bools["skip-build"],
			ForceWeb:  flags.Bools["force-web"] || flags.Bools["no-cache"],
		})
	case "macos:build-dmg":
		return cli.BuildMacOSDMG(repoRoot, cli.UnixBuildOptions{
			Arch:      flags.Strings["arch"],
			SkipWeb:   flags.Bools["skip-web"],
			SkipBuild: flags.Bools["skip-build"],
			ForceWeb:  flags.Bools["force-web"] || flags.Bools["no-cache"],
		})
	case "macos:package-all":
		return cli.PackageMacOSAllCommand(
			repoRoot,
			flags.Strings["archs"],
			flags.Strings["version"],
			flags.Bools["force-update"],
			flags.Bools["skip-web"],
			flags.Bools["skip-build"],
		)

	case "linux:build-bin":
		return cli.BuildLinuxBin(repoRoot, cli.UnixBuildOptions{
			Arch:      flags.Strings["arch"],
			SkipWeb:   flags.Bools["skip-web"],
			SkipBuild: flags.Bools["skip-build"],
			SkipTarGz: flags.Bools["skip-tar"],
			ForceWeb:  flags.Bools["force-web"] || flags.Bools["no-cache"],
		})
	case "linux:build-deb":
		return cli.BuildLinuxDeb(repoRoot, cli.UnixBuildOptions{
			Arch:      flags.Strings["arch"],
			SkipWeb:   flags.Bools["skip-web"],
			SkipBuild: flags.Bools["skip-build"],
			SkipTarGz: flags.Bools["skip-tar"],
			ForceWeb:  flags.Bools["force-web"] || flags.Bools["no-cache"],
		})
	case "linux:build-rpm":
		return cli.BuildLinuxRPM(repoRoot, cli.UnixBuildOptions{
			Arch:      flags.Strings["arch"],
			SkipWeb:   flags.Bools["skip-web"],
			SkipBuild: flags.Bools["skip-build"],
			SkipTarGz: flags.Bools["skip-tar"],
			ForceWeb:  flags.Bools["force-web"] || flags.Bools["no-cache"],
		})
	case "linux:build-appimage":
		return cli.BuildLinuxAppImage(repoRoot, cli.UnixBuildOptions{
			Arch:      flags.Strings["arch"],
			SkipWeb:   flags.Bools["skip-web"],
			SkipBuild: flags.Bools["skip-build"],
			SkipTarGz: flags.Bools["skip-tar"],
			ForceWeb:  flags.Bools["force-web"] || flags.Bools["no-cache"],
		})
	case "linux:package-all":
		return cli.PackageLinuxAllCommand(
			repoRoot,
			flags.Strings["archs"],
			flags.Strings["version"],
			flags.Bools["force-update"],
			flags.Bools["skip-web"],
			flags.Bools["skip-build"],
		)

	case "release:keygen":
		return cli.GenerateMygoUpdateKeypair(repoRoot, flags.Bools["force"])
	case "release:cross-compile":
		conc, _ := strconv.Atoi(flags.Strings["concurrency"])
		return cli.CrossCompileReleaseCommand(repoRoot, cli.CrossCompileReleaseOptions{
			Version:     flags.Strings["version"],
			Targets:     flags.Strings["targets"],
			OutDir:      flags.Strings["out-dir"],
			Concurrency: conc,
		})
	case "release:ship":
		return cli.ShipCloudRelease(repoRoot, cli.ShipCloudReleaseOptions{
			Bump:        flags.Bools["bump"] || flags.Bools["bump-version"],
			DryRun:      flags.Bools["dry-run"],
			Draft:       flags.Bools["draft"],
			Prerelease:  flags.Bools["prerelease"],
			ForceUpdate: flags.Bools["force-update"],
			AllowDirty:  flags.Bools["allow-dirty"],
			NoPush:      flags.Bools["no-push"],
			Dispatch:    flags.Bools["dispatch"],
			Watch:       flags.Bools["watch"],
			Notes:       flags.Strings["notes"],
			Ref:         flags.Strings["ref"],
			RepoOwner:   flags.Strings["repo-owner"],
			RepoName:    flags.Strings["repo-name"],
			Token:       flags.Strings["token"],
		})
	case "release:prepare":
		ghOut := flags.Strings["github-output"]
		if ghOut == "" {
			ghOut = os.Getenv("GITHUB_OUTPUT")
		}
		return cli.PrepareReleaseCommand(repoRoot, cli.PrepareReleaseOptions{
			Version:           flags.Strings["version"],
			Tag:               flags.Strings["tag"],
			RepoOwner:         flags.Strings["repo-owner"],
			RepoName:          flags.Strings["repo-name"],
			Token:             flags.Strings["token"],
			Draft:             flags.Bools["draft"],
			Prerelease:        flags.Bools["prerelease"],
			DryRun:            flags.Bools["dry-run"],
			RequireUpdaterKey: flags.Bools["require-updater-key"],
			GitHubOutputPath:  ghOut,
		})
	case "release:upload-assets":
		relID, _ := strconv.ParseInt(flags.Strings["release-id"], 10, 64)
		return cli.UploadAssetsCommand(repoRoot, cli.UploadAssetsOptions{
			ReleaseID:    relID,
			UploadURL:    flags.Strings["upload-url"],
			RepoOwner:    flags.Strings["repo-owner"],
			RepoName:     flags.Strings["repo-name"],
			Token:        flags.Strings["token"],
			ChecksumsOut: flags.Strings["checksums-out"],
			DryRun:       flags.Bools["dry-run"],
			Overwrite:    flags.Bools["overwrite-existing"] || flags.Bools["clobber"],
			Files:        flags.Positionals,
		})
	case "release:atomic-publish":
		relID, _ := strconv.ParseInt(flags.Strings["release-id"], 10, 64)
		expectedCount, _ := strconv.Atoi(flags.Strings["expected-count"])
		return cli.AtomicPublishCommand(repoRoot, cli.AtomicPublishOptions{
			Version:       flags.Strings["version"],
			ReleaseID:     relID,
			UploadURL:     flags.Strings["upload-url"],
			RepoOwner:     flags.Strings["repo-owner"],
			RepoName:      flags.Strings["repo-name"],
			Token:         flags.Strings["token"],
			ChecksumsGlob: flags.Strings["checksums"],
			ManifestDir:   flags.Strings["manifest-dir"],
			OutDir:        flags.Strings["out-dir"],
			ExpectedCount: expectedCount,
			Publish:       flags.Bools["publish"],
			KeepDraft:     flags.Bools["keep-draft"] || flags.Bools["draft"],
			Prerelease:    flags.Bools["prerelease"],
			DryRun:        flags.Bools["dry-run"],
		})
	case "release:build-update-bundle":
		return cli.BuildUpdateBundleCommand(repoRoot, flags.Strings["target"], flags.Strings["version"], flags.Strings["notes"], flags.Bools["force-update"])
	case "release:finalize-manifests":
		return cli.FinalizeReleaseManifests(repoRoot, flags.Strings["dir"], flags.Strings["version"])
	case "release:build-and-package":
		return cli.BuildAndPackageRelease(repoRoot, cli.WindowsBuildOptions{
			SkipTests:   flags.Bools["skip-tests"],
			SkipWeb:     flags.Bools["skip-web"],
			SkipBuild:   flags.Bools["skip-build"],
			ForceWeb:    flags.Bools["force-web"] || flags.Bools["no-cache"],
			Compression: flags.Strings["compression"],
		})
	case "release:publish-release":
		return cli.PublishGitHubRelease(repoRoot, cli.PublishReleaseOptions{
			Version:           flags.Strings["version"],
			Tag:               flags.Strings["tag"],
			ReleaseName:       flags.Strings["release-name"],
			RepoOwner:         flags.Strings["repo-owner"],
			RepoName:          flags.Strings["repo-name"],
			Token:             flags.Strings["token"],
			InstallerPath:     flags.Strings["installer-path"],
			Notes:             flags.Strings["notes"],
			ForceUpdate:       flags.Bools["force-update"],
			Draft:             flags.Bools["draft"],
			Prerelease:        flags.Bools["prerelease"],
			OverwriteExisting: flags.Bools["overwrite-existing"],
			DryRun:            flags.Bools["dry-run"],
			BumpVersion:       (flags.Bools["bump-version"] || flags.Bools["bump"]) && !flags.Bools["no-bump"],
			Rebuild:           flags.Bools["rebuild"] || flags.Bools["force-build"],
			SkipTests:         flags.Bools["skip-tests"],
			SkipWeb:           flags.Bools["skip-web"],
			SkipBuild:         flags.Bools["skip-build"],
			ForceWeb:          flags.Bools["force-web"] || flags.Bools["no-cache"],
			Compression:       flags.Strings["compression"],
		})

	default:
		fmt.Fprintf(os.Stderr, "[mote-cli] 未知命令: %s %s\n", group, sub)
		printUsage()
		return 2
	}
}

func printUsage() {
	fmt.Println(`Mote Unified Go CLI

用法:
  go -C backend run ./cmd/mote-cli <group> <command> [options]

支持的领域与命令:
  doctor      [--data-dir <dir>] [--json]                                         检查本机 Mote 后台连通性与账号概览
  account     platforms | list <platform> | quota <platform> <id> [--refresh] | switch <platform> <id> [--launch|--no-launch] [--target <v>]
  mcp         serve [--data-dir <dir>]                                            启动本机 stdio MCP Server（零外部依赖）
  arch        gen-rpc [--feature <id>] | gen-trace [--feature <id>] | gen-contracts [--feature <id>] | check [--scope <id>] [--base <ref>] | test-feature <id>
  changelog   next-version | add <entry>... | bump [--notes <text>] | check | normalize
  windows     generate-icon | stop-processes [--root <dir>] | build-exe [--skip-tests] [--skip-web] [--skip-build] | build-installer [--skip-web] [--skip-build] [--compression fast|normal|max] | build-portable [--skip-build] | package-all [--skip-web] [--skip-build]
  macos       build-app [--arch arm64|amd64] [--skip-web] [--skip-build] | build-dmg [--arch arm64|amd64] [--skip-web] [--skip-build] | package-all [--archs arm64,amd64] [--skip-web] [--skip-build]
  linux       build-bin [--arch amd64|arm64] [--skip-web] [--skip-build] | build-deb | build-rpm | build-appimage | package-all [--archs amd64,arm64] [--skip-web] [--skip-build]
  release     keygen [--force] | ship [--bump] [--watch] [--dry-run] [--draft] [--prerelease] [--force-update] [--allow-dirty] [--dispatch] | cross-compile [--targets ...] | prepare | upload-assets | atomic-publish | build-and-package | publish-release`)
}

// normalizeShipCompatArgs 兼容原有 PowerShell 风格单横杠参数（如 -Bump / -DryRun / -AllowDirty），保障双击脚本零迁移成本。
func normalizeShipCompatArgs(args []string) []string {
	compat := map[string]string{
		"-bump":        "--bump",
		"-dryrun":      "--dry-run",
		"-draft":       "--draft",
		"-prerelease":  "--prerelease",
		"-forceupdate": "--force-update",
		"-allowdirty":  "--allow-dirty",
		"-nopush":      "--no-push",
		"-watch":       "--watch",
		"-dispatch":    "--dispatch",
		"-notes":       "--notes",
		"-ref":         "--ref",
	}
	out := make([]string, 0, len(args))
	for _, a := range args {
		lower := strings.ToLower(strings.TrimSpace(a))
		if lower == "-tag" {
			// 默认即走原子 Tag 推送，忽略冗余 -Tag 兼容参数
			continue
		}
		if mapped, ok := compat[lower]; ok {
			out = append(out, mapped)
			continue
		}
		out = append(out, a)
	}
	return out
}
