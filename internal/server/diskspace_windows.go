//go:build windows

package server

// diskSpace is not available when the app runs outside a container on Windows (development only).
func diskSpace(string) (free, total int64, ok bool) { return 0, 0, false }
