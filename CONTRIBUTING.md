# Contributing to Castrarium

## Branching model

- `main` — production branch. Only ever updated by promoting `dev`. No other branch may be merged into `main`.
- `dev` — default branch and development integration branch. All feature/fix work merges here first.
- All development happens on a separate branch cut from `dev` (e.g. `feature/x`, `fix/y`), never committed to `dev` or `main` directly.

Flow: `feature/*` → PR into `dev` → PR from `dev` → `main`.

## Pull requests

- Every PR must target `dev` (or, for a release promotion, `main` from `dev` only).
- Every PR must be linked to at least one issue (e.g. `Closes #123` in the description). This is enforced by CI.
- @Fouchger is the sole administrator and must approve every PR before it can be merged.
- All merges use **squash and merge**.

## Issues and the project board

- Every new issue is automatically added to the [project board](https://github.com/users/Fouchger/projects/11).
- Keep issue fields (Status, Phase, Priority, Compliance-sensitive, Roadmap Status, Castrarium ID) up to date as work progresses.

## Wiki

- The repository [Wiki](../../wiki) is the source of truth for design notes, architecture decisions, and workflow docs.
- Any change that affects workflow, architecture, or setup must update the relevant wiki page as part of the same PR (or immediately after merge).

## Docker

- The project builds and ships Docker images. `docker.yml` builds the image on every PR and pushes it to GHCR (`ghcr.io/fouchger/castrarium`) on pushes to `dev` (tag `dev`) and `main` (tag `latest`).
