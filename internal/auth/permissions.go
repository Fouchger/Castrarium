// Package auth holds the identity primitives: permissions, passwords, sessions and rate limiting.
package auth

// Permission is a bit in the user's permission mask. Values are Seerr's, so stored data and
// API clients stay compatible. Flags for features not built yet are defined on purpose.
type Permission int64

const (
	None               Permission = 0
	Admin              Permission = 2
	ManageSettings     Permission = 4
	ManageUsers        Permission = 8
	ManageRequests     Permission = 16
	Request            Permission = 32
	Vote               Permission = 64
	AutoApprove        Permission = 128
	AutoApproveMovie   Permission = 256
	AutoApproveTV      Permission = 512
	Request4K          Permission = 1024
	Request4KMovie     Permission = 2048
	Request4KTV        Permission = 4096
	RequestAdvanced    Permission = 8192
	RequestView        Permission = 16384
	AutoApprove4K      Permission = 32768
	AutoApprove4KMovie Permission = 65536
	AutoApprove4KTV    Permission = 131072
	RequestMovie       Permission = 262144
	RequestTV          Permission = 524288
	ManageIssues       Permission = 1048576
	ViewIssues         Permission = 2097152
	CreateIssues       Permission = 4194304
	AutoRequest        Permission = 8388608
	AutoRequestMovie   Permission = 16777216
	AutoRequestTV      Permission = 33554432
	RecentView         Permission = 67108864
	WatchlistView      Permission = 134217728
	ManageBlocklist    Permission = 268435456
	ManageDownloads    Permission = 536870912 // Castrarium's own: the downloader setup (VPN, qBittorrent) and, later, what is downloaded
	ViewBlocklist      Permission = 1073741824
)

// allKnown is the union of every defined flag; unknown bits are stripped from input.
const allKnown = Admin | ManageSettings | ManageUsers | ManageRequests | Request | Vote |
	AutoApprove | AutoApproveMovie | AutoApproveTV | Request4K | Request4KMovie | Request4KTV |
	RequestAdvanced | RequestView | AutoApprove4K | AutoApprove4KMovie | AutoApprove4KTV |
	RequestMovie | RequestTV | ManageIssues | ViewIssues | CreateIssues | AutoRequest |
	AutoRequestMovie | AutoRequestTV | RecentView | WatchlistView | ManageBlocklist | ViewBlocklist | ManageDownloads

// Sanitize removes bits that are not defined permissions.
func Sanitize(p int64) int64 { return p & int64(allKnown) }

// Has reports whether mask grants every wanted permission. Admin grants everything.
func Has(mask int64, want ...Permission) bool {
	if mask&int64(Admin) != 0 {
		return true
	}
	for _, w := range want {
		if mask&int64(w) != int64(w) {
			return false
		}
	}
	return true
}

// HasAny reports whether mask grants at least one of the wanted permissions.
func HasAny(mask int64, want ...Permission) bool {
	if mask&int64(Admin) != 0 {
		return true
	}
	for _, w := range want {
		if mask&int64(w) == int64(w) {
			return true
		}
	}
	return false
}
