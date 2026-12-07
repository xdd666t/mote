//go:build !windows

package systools

func listWindowsPortsNative() ([]PortEntry, bool) {
	return nil, false
}
