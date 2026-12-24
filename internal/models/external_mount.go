package models

// ExternalMount maps a host folder (e.g. a separate physical drive) into
// the app and/or qbittorrent containers at /data/<Name> — see
// internal/dockerctl's compose override generation. Unlike RootFolder,
// saving one of these actually changes what's mounted into a container
// (and briefly recreates it to apply that), rather than just registering
// a path already mounted.
type ExternalMount struct {
	ID               int    `json:"id"`
	Name             string `json:"name"`
	HostPath         string `json:"hostPath"`
	MountApp         bool   `json:"mountApp"`
	MountQbittorrent bool   `json:"mountQbittorrent"`
}

// ContainerPath is where this mount appears inside a container it's
// applied to.
func (m ExternalMount) ContainerPath() string {
	return "/data/" + m.Name
}
