//go:build !unix

package server

// movieLibFreeSpace is not available on this platform; -1 means unknown.
func movieLibFreeSpace(string) int64 { return -1 }
