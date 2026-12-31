package server

import (
	"os"
	"regexp"
	"strings"
)

var releaseVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// versionFor picks the version to report. A published release re-tags the image that dev-merge built, so the build
// still says dev-<commit>; the release compose file passes CASTRARIUM_VERSION (the pinned release number), which
// replaces it. Anything that is not a plain X.Y.Z (for example "latest") is ignored.
func versionFor(built, env string) string {
	if strings.HasPrefix(built, "dev") && releaseVersion.MatchString(env) {
		return env
	}
	return built
}

func init() { Version = versionFor(Version, os.Getenv("CASTRARIUM_VERSION")) }
