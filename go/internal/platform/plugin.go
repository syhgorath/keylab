package platform

import "runtime"

// PluginBinary: eklenti programının bu bilgisayardaki dosya adı (<ad>-<os>-<mimari>); aynı USB'de birkaç sistemin dosyası yan yana durabilir.
func PluginBinary(name string) string { return pluginBinary(name, runtime.GOOS, runtime.GOARCH) }

func pluginBinary(name, goos, arch string) string {
	n := name + "-" + goos + "-" + arch
	if goos == "windows" {
		n += ".exe"
	}
	return n
}
