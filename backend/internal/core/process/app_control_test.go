package process

import (
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestFilterAndAppendEnvRemovesAndDeduplicates(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"HTTP_PROXY=http://old:7890",
		"http_proxy=http://old:7890",
		"HTTPS_PROXY=http://old:7890",
		"KEEP_ME=1",
	}
	got := filterAndAppendEnv(
		base,
		[]string{"HTTPS_PROXY"},
		[]string{"HTTP_PROXY=http://127.0.0.1:18080", "NEW_VAR=ok"},
	)
	joined := strings.Join(got, "\n")
	if strings.Contains(joined, "http://old:7890") {
		t.Fatalf("expected old proxy env stripped/deduped, got:\n%s", joined)
	}
	if strings.Contains(joined, "HTTPS_PROXY=") {
		t.Fatalf("expected HTTPS_PROXY removed, got:\n%s", joined)
	}
	if !strings.Contains(joined, "HTTP_PROXY=http://127.0.0.1:18080") || !strings.Contains(joined, "KEEP_ME=1") || !strings.Contains(joined, "NEW_VAR=ok") {
		t.Fatalf("expected overridden and preserved env entries, got:\n%s", joined)
	}
}

func TestFindPIDsByImageAndCmdlineMatchesSelfOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-only cmdline query test")
	}
	selfPID := uint32(os.Getpid())
	// 当前 go test 二进制名称包含 .test.exe 且命令行包含测试标志
	pids := FindPIDsByImageAndCmdline(nil, "TestFindPIDsByImageAndCmdlineMatchesSelfOnWindows")
	found := false
	for _, p := range pids {
		if p == selfPID {
			found = true
			break
		}
	}
	if !found {
		// 若运行整个包测试，命令行可能不含具体测试名，改用 os.Args[0] 验证
		pids2 := FindPIDsByImageAndCmdline(nil, os.Args[0])
		for _, p := range pids2 {
			if p == selfPID {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatalf("expected FindPIDsByImageAndCmdline to locate current test PID %d", selfPID)
	}
}
