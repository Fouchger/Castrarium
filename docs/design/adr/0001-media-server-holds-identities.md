# ADR 0001: the media server holds the identities

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-29 |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |

## Context

Castrarium ports Seerr, whose central idea is that it has no sign-up of its own: a person proves who they are to
Plex, Jellyfin or Emby, and Seerr trusts the answer.

## Decision

The media server stays external and holds the identities. The first person to sign in through it while Castrarium has
no users becomes the owner. Local users (email and password stored by Castrarium) still exist for people without a
media-server account and as a fallback.

## Consequences

- A media server must exist and be reachable at first run.
- The owner must be an administrator on that media server.
- Castrarium stores media-server tokens, so they are encrypted at rest and never returned by the API.
- The first-run host address comes from an unauthenticated visitor, which needs the protections described in the
  security section of the [auth and first-run design](../features/auth-and-first-run.md).

## Alternatives considered

Own sign-up with email and password for everyone. Rejected: duplicates the identities people already manage in
their media server and departs from the behaviour being ported.
