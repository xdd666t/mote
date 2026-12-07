//go:build !darwin && !linux

package platform

// ApplyProcessRuntimeHygiene 在非 Unix 平台为空操作。
func ApplyProcessRuntimeHygiene() {}
