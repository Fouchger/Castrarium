// Package version exposes this build's git commit, for Settings > Docker's
// update-available check — comparing this against dev's latest commit on
// GitHub is how that page knows a newer image exists, since every build
// here is pushed as :dev or :latest rather than under its own version tag.
package version

// CommitSHA is set at build time via -ldflags "-X .../version.CommitSHA=...”
// (see the Dockerfile's COMMIT_SHA build arg and .github/workflows/docker.yml,
// which passes the real git SHA). Left as "local" for a dev build run
// straight from source, which never claims an update is available.
var CommitSHA = "local"
