//go:build !darwin && !linux

package platform

import "os"

// IsTerminal: bu işletim sisteminde gömülü terminal yok; güvenli tarafta kalınır (false: hiçbir şey sorulmaz).
func IsTerminal(*os.File) bool { return false }
