//go:build !darwin

package platform

// MountSource: App Translocation yalnız macOS'tadır.
func MountSource(string) string { return "" }
