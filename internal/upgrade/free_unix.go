//go:build unix

package upgrade

import "syscall"

// FreeSpace is the number of bytes free to a normal user at path, or -1 when it cannot be read.
func FreeSpace(path string) int64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return -1
	}
	return int64(uint64(st.Bavail) * uint64(st.Bsize))
}
