//go:build !windows

package cli

func stopMoteProcessesNative(_ string) int {
	return -1
}
