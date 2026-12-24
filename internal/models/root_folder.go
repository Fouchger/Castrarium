package models

// RootFolder is a path the app container can see — already mounted via
// docker-compose.yml, same as Radarr's own Root Folders never create a
// Docker mount themselves. FreeSpaceBytes and Accessible are computed live
// when listing (internal/httpapi/root_folder_handlers.go), not stored.
type RootFolder struct {
	ID             int    `json:"id"`
	Path           string `json:"path"`
	Accessible     bool   `json:"accessible"`
	FreeSpaceBytes int64  `json:"freeSpaceBytes"`
}
