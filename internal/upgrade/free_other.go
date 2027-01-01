//go:build !unix

package upgrade

// FreeSpace is not known on this system.
func FreeSpace(string) int64 { return -1 }
