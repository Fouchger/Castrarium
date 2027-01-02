#!/usr/bin/env bash
# Release automation checks (after the release is PUBLISHED). Read only: it asks GitHub and the registry, it creates and changes nothing.
#   VERSION=0.0.5 bash release-checks.sh
# Needs curl, and docker for the image checks (docker manifest inspect reads the registry's manifest; it does not pull layers, but it does contact
# ghcr.io: Fouchger's OK first, like any download). Uses the anonymous GitHub API (60 calls an hour per address): about 4 calls.
# What it checks follows .github/workflows/release.yml of dev 482085f: main holds RELEASE (version and source commit), the workflow re-tags the images
# built on dev with VERSION and latest, and creates the GitHub release. Written 2027-01-02; NOT YET RUN (v0.0.5 is not published).
V="${VERSION:?set VERSION, for example 0.0.5}"; REPO=Fouchger/Castrarium; IMG=ghcr.io/fouchger/castrarium; SOL=ghcr.io/fouchger/castrarium-solver
pass=0; fail=0
ok()  { echo "PASS  $1"; pass=$((pass+1)); }
bad() { echo "FAIL  $1  ($2)"; fail=$((fail+1)); }
chk() { if eval "$2"; then ok "$1"; else bad "$1" "$2"; fi; }
rel=$(curl -fsS -H 'Accept: application/vnd.github+json' "https://api.github.com/repos/$REPO/releases/tags/v$V" 2>/dev/null)
chk "R-01 a GitHub release v$V exists"                       "echo '$rel' | grep -q '\"tag_name\": *\"v$V\"'"
chk "R-02 it is not a draft and not a pre-release"           "echo '$rel' | grep -q '\"draft\": *false' && echo '$rel' | grep -q '\"prerelease\": *false'"
chk "R-03 it is the LATEST release (upgrade.sh and the app read it)" "curl -fsS https://api.github.com/repos/$REPO/releases/latest | grep -q '\"tag_name\": *\"v$V\"'"
chk "R-04 it has release notes (a body)"                     "echo '$rel' | grep -q '\"body\": *\"[^\"]\\{20,\\}'"
raw=$(curl -fsS "https://raw.githubusercontent.com/$REPO/main/RELEASE" 2>/dev/null)
chk "R-05 main has a RELEASE file naming version=$V"         "echo '$raw' | grep -q '^version=$V\$'"
src=$(echo "$raw" | sed -n 's/^source=//p')
chk "R-06 RELEASE names a 40-character dev commit as its source" "echo '$src' | grep -Eq '^[0-9a-f]{40}\$'"
comp=$(curl -fsS "https://raw.githubusercontent.com/$REPO/main/docker-compose.yml" 2>/dev/null)
chk "R-07 main's docker-compose.yml pins $V as the default image tag" "echo '$comp' | grep -q 'CASTRARIUM_VERSION:-$V}'"
chk "R-08 main has the package files: install.sh and upgrade.sh" "curl -fsS -o /dev/null https://raw.githubusercontent.com/$REPO/main/install.sh && curl -fsS -o /dev/null https://raw.githubusercontent.com/$REPO/main/upgrade.sh"
chk "R-09 main holds only the package (no Go source at the top level)" "! curl -fsS -o /dev/null https://raw.githubusercontent.com/$REPO/main/go.mod"
if command -v docker >/dev/null 2>&1; then
  chk "R-10 image $IMG:$V exists"                              "docker manifest inspect $IMG:$V >/dev/null 2>&1"
  chk "R-11 image $IMG:latest exists"                          "docker manifest inspect $IMG:latest >/dev/null 2>&1"
  chk "R-12 solver image $SOL:$V exists"                       "docker manifest inspect $SOL:$V >/dev/null 2>&1"
  if command -v jq >/dev/null 2>&1 || docker buildx version >/dev/null 2>&1; then
    a=$(docker buildx imagetools inspect $IMG:$V 2>/dev/null | sed -n 's/^Digest: *//p' | head -1); b=$(docker buildx imagetools inspect $IMG:latest 2>/dev/null | sed -n 's/^Digest: *//p' | head -1)
    chk "R-13 $V and latest are the SAME image (digest $a)" "[ -n '$a' ] && [ '$a' = '$b' ]"
    if [ -n "$src" ]; then s=$(docker buildx imagetools inspect $IMG:sha-$src 2>/dev/null | sed -n 's/^Digest: *//p' | head -1); chk "R-14 $V is the image built for the source commit ${src:0:8} (sha- tag, digest $s)" "[ -n '$s' ] && [ '$s' = '$a' ]"; fi
    sa=$(docker buildx imagetools inspect $SOL:$V 2>/dev/null | sed -n 's/^Digest: *//p' | head -1)
    chk "R-15 the solver $V is an image, not empty (digest $sa)" "[ -n '$sa' ]"
  else echo "INFO  docker buildx not available: R-13 .. R-15 (same digest for $V and latest) not run"; fi
else echo "INFO  docker not available: R-10 .. R-15 (images) not run"; fi
echo "----"; echo "passed $pass, failed $fail"; [ "$fail" -eq 0 ]
