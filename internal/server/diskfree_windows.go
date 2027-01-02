//go:build windows

package server

// freeBytes is not known on Windows builds (Castrarium runs in a Linux container); the free-space check is then skipped.
func freeBytes(dir string) (int64, bool) { return 0, false }
