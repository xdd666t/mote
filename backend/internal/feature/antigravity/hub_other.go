//go:build !darwin

package antigravity

import "context"

func snapshotMacSharedHubs(_ string, _ string, _ bool) []agHubSnapshot {
	return nil
}

func stopMacSharedHubs(_ context.Context, _ []agHubSnapshot) ([]agHubSnapshot, []string) {
	return nil, nil
}

func restartMacSharedHubs(_ context.Context, _ []agHubSnapshot) []string {
	return nil
}
