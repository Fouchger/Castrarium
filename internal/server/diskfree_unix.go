//go:build !windows

package server

import "syscall"

// freeBytes is the space a normal user can still use on the file system that holds dir; ok is false when it is not known.
func freeBytes(dir string) (n int64, ok bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, false
	}
	return int64(st.Bavail) * int64(st.Bsize), true
}
