#!/usr/bin/env bash
# Run from the repository root by the release workflow (step=propose). Fails when the third party licence reports are stale:
#  1. go-modules.md is regenerated with scripts/licence-report.sh and must equal the committed file;
#  2. container-images.md is written by hand (its licences come from each upstream's own page), so it cannot be
#     regenerated. It is checked mechanically instead: every image in the two compose files must be named in it.
# It changes nothing that is committed: on a difference it prints what to do and exits 1. The fix is a normal PR into dev.
set -euo pipefail
bad=0

bash scripts/licence-report.sh
if ! git diff --exit-code --stat -- THIRD_PARTY_LICENSES/go-modules.md; then
  echo "::error file=THIRD_PARTY_LICENSES/go-modules.md::go-modules.md is out of date. Run scripts/licence-report.sh, commit the result in a PR into dev, wait for dev-merge, then run the release again."
  bad=1
fi

while read -r image; do
  name=${image%%@*}; name=${name%%:*}   # drop the digest and the tag
  if ! grep -qF "\`$name" THIRD_PARTY_LICENSES/container-images.md; then
    echo "::error file=THIRD_PARTY_LICENSES/container-images.md::The image $name is in a compose file but not in container-images.md. Add it with its licence, in a PR into dev, then run the release again."
    bad=1
  fi
done < <(grep -hE '^\s*image:' docker-compose.yml release/docker-compose.yml | sed -E 's/^\s*image:\s*//; s/\r$//' | sort -u)

[[ $bad == 0 ]] && echo "Licence reports are current."
exit "$bad"
