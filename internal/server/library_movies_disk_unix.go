//go:build unix

package server

import "syscall"

// movieLibFreeSpace is the free space in bytes of the file system holding p, or -1 when it cannot be read.
func movieLibFreeSpace(p string) int64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(p, &st); err != nil {
		return -1
	}
	return int64(uint64(st.Bavail) * uint64(st.Bsize))
}
