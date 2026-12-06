//go:build !windows

package antigravity

import "os"

func prepareExecutableBinaryFile(path string) error {
	return os.Chmod(path, 0o755)
}

func ensureUserPathContains(_ string) error {
	return nil
}
