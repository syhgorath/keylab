//go:build !darwin && !linux

package main

import "os"

// pendingOutput: bu işletim sisteminde gömülü terminal yok.
func pendingOutput(*os.File) int { return 0 }
