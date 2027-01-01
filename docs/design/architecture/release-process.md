# Release process

| | |
|---|---|
| Status | Implemented |
| Owner | Fouchger |
| Verified against | `e90b156` (`dev`), `.github/workflows/release.yml`, `release/`, `docker-compose.test.yml` |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [Production deployment](../../wiki/Production-Deployment.md) (what the installer does), [architecture overview](overview.md) |

## 1. Summary

Development happens on `dev`. A release is made by hand, in two runs of one workflow with a pull request between them.
`main` holds only the published package: no source and no workflow files, so a merge into `main` cannot start anything.
Nothing in the release is automatic.

## 2. How a release is made

```mermaid
sequenceDiagram
    actor Admin as Administrator
    participant Dev as dev branch
    participant CI as dev-merge workflow
    participant Rel as release workflow
    participant Main as main branch
    participant GHCR as ghcr.io images

    Dev->>CI: merge to dev
    CI->>GHCR: build and push castrarium:sha-DEVSHA
    Admin->>Rel: run step=propose, version=X.Y.Z
    Rel->>GHCR: image for the dev commit must exist
    Rel->>Rel: branch release/vX.Y.Z from main, replace its files with the package
    Rel-->>Admin: link to open the pull request to main
    Admin->>Main: open and merge the pull request
    Admin->>Rel: run step=publish, same version
    Rel->>Main: read RELEASE (version and source commit)
    Rel->>GHCR: re-tag sha-SOURCE as X.Y.Z and latest, no rebuild
    Rel->>Main: create the GitHub release vX.Y.Z on main
```

*Caption: the two manual runs and the merge between them. Each arrow from the administrator is a human action.*

1. **Merge to `dev` and wait** for the `dev-merge` workflow to push `ghcr.io/fouchger/castrarium:sha-<commit>` for the
   tip of `dev`.
2. **Run the `release` workflow** from the Actions tab (it is only ever started by hand, `workflow_dispatch`) with
   `step=propose` and `version=X.Y.Z`. The version must be three plain numbers (no `v`, no pre-release).
   It first checks that the licence reports are current (see section 4). It stops if the app image or the solver image for the `dev` tip does not exist yet (`dev-merge` tags both with `sha-<commit>` on every merge) or the tag `vX.Y.Z` already exists. Otherwise it cuts
   `release/vX.Y.Z` from `main`, deletes everything in it and copies in the package, sets the compose default image
   version to `X.Y.Z`, writes a `RELEASE` file (`version=` and `source=<dev commit>`), and pushes the branch. It prints a
   link to open the pull request but does not open it.
3. **Open and merge that pull request** into `main`.
4. **Run the workflow again** with `step=publish` and the same version. It first checks that the latest commit on `main` comes from the merged `release/vX.Y.Z` pull request. It reads `RELEASE` on `main` (the version must
   match and the source must be a full commit hash), re-tags the already-built `castrarium:sha-<source>` image as
   `X.Y.Z` and `latest`, re-tags the solver image of the same commit (`castrarium-solver:sha-<source>`), and creates the GitHub release `vX.Y.Z` with generated notes on the
   current commit of `main`.

## 3. What is in the package

`docker-compose.yml`, `.env.example`, `README.md` and `install.sh` from `release/`, `LICENSE`, `scripts/setup-shared-drive.sh`
and `RELEASE`. `release/docker-compose.yml` has to be kept in step with the root `docker-compose.yml` by hand (the root one
builds from source). The installer and what it does on a host are in
[Production deployment](../../wiki/Production-Deployment.md).

Image tags on `ghcr.io/fouchger/castrarium`: `dev`, `sha-<commit>`, `X.Y.Z` and `latest`. `latest` and `X.Y.Z` exist only
after a release. Releases `v0.0.1`, `v0.0.2` and `v0.0.3` have been published.

## 4. Things to know

- The solver image is re-tagged from its **current** `dev` tag, not from the source commit, so a solver pushed to `dev`
  after the proposal goes out in the release.
- Publish checks that `main` holds the right version, not that it was this branch's pull request that was merged.
- Running `publish` twice for one version re-tags the images again and then fails when it creates the release, because the
  tag exists.
- The workflow's own header says it lives on `dev`, the default branch. The Actions tab only offers "Run workflow" for
  workflow files on the default branch.
- No version number is kept in a file on `dev`: it lives in the compose default and in `RELEASE` on `main`.
- The `dev-merge` workflow builds each image with `VERSION=dev-<first 7 characters of the commit>` (it becomes the app's `server.Version` and the `User-Agent` sent to MusicBrainz). A release only re-tags that image, so the image itself still says `dev-<commit>`. The release compose file passes `CASTRARIUM_VERSION` (the pinned release number) into the container, and `internal/server/version.go` uses it instead when the build name starts with `dev` and the value is a plain `X.Y.Z`; so a published release reports `X.Y.Z`. A value such as `latest` is ignored.
- **The licence reports must be current.** The `propose` step runs `.github/scripts/check-licence-reports.sh` on the `dev` checkout before it builds the package (#178). It regenerates `THIRD_PARTY_LICENSES/go-modules.md` with `scripts/licence-report.sh` (Docker, go-licenses) and fails when the result differs from the committed file. The checksums of `go.mod` and `go.sum` in that file ignore carriage returns (#187), so a Windows checkout and Linux CI give the same value; before that fix the first attempt at `v0.0.3` failed here only because the committed checksums had been made from CRLF files. `container-images.md` is written by hand, so it cannot be regenerated: the script checks that every `image:` in `docker-compose.yml` and `release/docker-compose.yml` is named in it. It commits nothing. On a failure the run names the file and the fix: regenerate (or add the image and its licence), merge a pull request into `dev`, wait for `dev-merge`, and run `propose` again. The check runs before the image and tag checks, so even a version that is already released fails here first if the reports are stale.
- Running `publish` again for a version that is already released re-tags the images again and does nothing else; the GitHub release is created once.

## 5. Reference containers for development

`docker-compose.test.yml` (project `castrarium-test`, on the existing `castrarium` network) starts throw-away Jellyfin
(6981), Emby (6982), Seerr (6983), Radarr (6984) and Sonarr (6985), bound to `127.0.0.1`, as references to compare
Castrarium's pages against. Radarr and Sonarr rename and move files:
give them sandbox media, never the real library. It is not part of the product or the release package.

## 6. Pull request checks and merging

The rules are in `CONTRIBUTING.md` and `CLAUDE.md` at the top of the repository; this is what the workflows do.

- **Branches.** Work goes on a branch of this repository cut from `dev`, never on `dev` or `main`. `main` accepts only `release/vX.Y.Z` branches made by the release workflow. The `enforce-branch-policy` check fails otherwise.
- **Linked issue.** Every pull request into `dev` must name an issue in its description (for example `Closes #123`), made with the Task form. The `require-linked-issue` check fails otherwise. Documentation pull requests are no exception.
- **Tests.** The `test` check runs `go vet` and `go test` on a pull request into `dev`; it does not run for a pull request into `main` or when only the description was edited. It is also skipped when the change touches only documentation: `docs/`, `THIRD_PARTY_LICENSES/`, `release/`, issue templates, `.github/CODEOWNERS` and the pull request template, top-level `.md` files and `LICENSE`. Anything else counts as code, including the workflows and scripts under `.github/`, so a change to the CI itself runs the tests. `.github/scripts/code-changed.sh` gives the answer; the workflow runs it with `bash`, fails the job unless it prints exactly `true` or `false`, and logs `code changed: true` or `false`, so a script error can no longer make the tests silently not run (this happened before #152).
- **Reviews.** `dev` and `main` require one approval and a code-owner review (`.github/CODEOWNERS` names Fouchger for everything); the administrator may bypass both. `CONTRIBUTING.md` states this; the branch protection itself is a repository setting that this page does not check.
- **After the merge.** `dev-merge` no longer repeats the tests. It builds the images once per merge, except that a docs-only merge re-tags the previous commit's image as `sha-<commit>` and `dev` instead of building (it builds if that image is missing). "Docs-only" is decided by the same `code-changed.sh` rule and the same exact `true`/`false` check, so a script error fails the run instead of skipping the build. So an image from a docs-only merge still carries the `VERSION` (`dev-<commit>`) of the earlier build.
- **Docs.** Code pull requests do not change `docs/`; documentation is its own pull request, written from merged code. When one merges into `dev`, the `docs` workflow checks the links and publishes the wiki (see [ADR 0002](../adr/0002-single-source-documentation.md)); the `wiki-drift` workflow opens an issue when someone edits the generated wiki by hand on github.com.
