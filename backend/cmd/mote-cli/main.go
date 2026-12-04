package main

import (
	"fmt"
	"os"

	"mote/backend/internal/cli"
)

func main() {
	if len(os.Args) < 3 {
		printUsage()
		os.Exit(1)
	}
	repoRoot, err := cli.FindRepoRoot()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}

	group, sub := os.Args[1], os.Args[2]
	switch group + ":" + sub {
	case "arch:gen-rpc":
		if err := cli.GenerateRPCContract(repoRoot); err != nil {
			fmt.Fprintf(os.Stderr, "[arch gen-rpc] 失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("[arch gen-rpc] 已同步生成 web/packages/app/desktop-ipc/src/RpcContractMap.ts")
	case "arch:check":
		os.Exit(cli.RunArchCheck(repoRoot))
	case "windows:build-exe":
		os.Exit(cli.BuildWindowsExe(repoRoot))
	default:
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Usage: mote-cli <group> <command>")
	fmt.Println("  arch gen-rpc       从 Go rpc_catalog.go 生成前端强类型 RpcContractMap.ts")
	fmt.Println("  arch check         执行全仓分层边界、行数预算、RPC 零漂移与 OperationTrace 门禁")
	fmt.Println("  windows build-exe  构建前端 + 零 CGO Windows EXE 并执行 --smoke-verify")
}
