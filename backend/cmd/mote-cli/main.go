package main

import (
	"fmt"
	"os"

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
	if len(args) < 2 {
		fmt.Fprintf(os.Stderr, "[mote-cli] 缺少子命令，当前参数: %v\n", args)
		printUsage()
		return 2
	}

	group, sub := args[0], args[1]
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
	}
	flags := cli.ParseArgsFlexible(args[2:], valFlags)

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
			ForceWeb:    flags.Bools["force-web"] || flags.Bools["no-cache"],
			Compression: flags.Strings["compression"],
		})
	case "windows:build-installer":
		return cli.BuildWindowsInstaller(repoRoot, cli.WindowsBuildOptions{
			SkipTests:   flags.Bools["skip-tests"],
			ForceWeb:    flags.Bools["force-web"] || flags.Bools["no-cache"],
			Compression: flags.Strings["compression"],
		})

	case "release:keygen":
		return cli.GenerateMygoUpdateKeypair(repoRoot, flags.Bools["force"])
	case "release:build-and-package":
		return cli.BuildAndPackageRelease(repoRoot, cli.WindowsBuildOptions{
			SkipTests:   flags.Bools["skip-tests"],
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
  arch        gen-rpc [--feature <id>] | gen-trace [--feature <id>] | gen-contracts [--feature <id>] | check [--scope <id>] [--base <ref>] | test-feature <id>
  changelog   next-version | add <entry>... | bump [--notes <text>] | check | normalize
  windows     generate-icon | stop-processes [--root <dir>] | build-exe [--skip-tests] [--force-web] | build-installer [--skip-tests] [--force-web] [--compression fast|normal|max]
  release     keygen [--force] | build-and-package [--skip-tests] [--force-web] [--compression fast|normal|max] | publish-release [--bump-version] [--no-bump] [--rebuild] [--force-web] [--compression fast|normal|max] [--force-update] [--draft] [--prerelease] [--overwrite-existing] [--dry-run] [--notes <text>] [--version <x.y.z>]`)
}
