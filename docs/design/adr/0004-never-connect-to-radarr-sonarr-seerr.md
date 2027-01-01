# ADR 0004: Castrarium never connects to Radarr, Sonarr or Seerr

| | |
|---|---|
| Status | Accepted |
| Date | 2027-01-01 |
| Issues | [#334](https://github.com/Fouchger/Castrarium/issues/334), [#335](https://github.com/Fouchger/Castrarium/issues/335), [#336](https://github.com/Fouchger/Castrarium/issues/336), [#337](https://github.com/Fouchger/Castrarium/issues/337) (the documents), [#327](https://github.com/Fouchger/Castrarium/issues/327) (the code: setup step 4) |

## Context

Castrarium rewrites Seerr (requests and discovery), Radarr (movies), Sonarr (series) and Lidarr (music) in one
application. The first design document ([Authentication and first run](../features/auth-and-first-run.md)) was written
as a port of Seerr "100%" and so listed Seerr's **services** feature: connecting external Radarr and Sonarr servers,
sending approved requests to them, scanning them and syncing their downloads, later extended to "route a request to
either an external server or the built-in managers". Several pages said requests were "not yet" sent to Radarr or
Sonarr, which reads as if a connection is coming. That wording was the source of confusion about what Castrarium is.

Facts in the code at the time of the decision (read from `dev` on 2027-01-01): there is no Radarr, Sonarr or Seerr
client, no `settings/radarr`, `settings/sonarr` or `service` route, and no setting for a server address. The only
trace was setup step 4 ("Configure Services"), which showed a note and **Finish Setup**. It was removed by
[#327](https://github.com/Fouchger/Castrarium/issues/327) (merged in #328, after this decision).

## Decision

**Castrarium never connects to Radarr, Sonarr or Seerr.** It does their work itself. Seerr's services feature is **not
ported**, the setup wizard has no services step, and no page, setting or message offers a connection. Requests are
fulfilled by Castrarium's own libraries, indexers and downloader work, not by handing them to another program.

## Consequences

- The parity target "100% of Seerr" means the Seerr features that make sense inside Castrarium. It excludes the
  `service` API group, `settings/radarr`, `settings/sonarr`, the Radarr and Sonarr scan and download-sync jobs and the
  wizard's step 4. This is recorded in [section 1.1](../features/auth-and-first-run.md) of the first-run design.
- Wording changes from "not yet sent to Radarr or Sonarr" to "Castrarium does not use Radarr or Sonarr". A request
  is recorded and approved inside Castrarium; what fulfils it is Castrarium's own work (indexers exist; the downloader
  is not built).
- Comparisons ("same defaults as Sonarr, Radarr and Lidarr"), licence and port notes and the reference containers for
  development (`docker-compose.test.yml`) are unaffected: they compare behaviour, they do not connect.
- **Not decided here:** the ratings lookup that reads `api.radarr.video` (a public ratings service, not a Radarr
  server) is a separate question ([#332](https://github.com/Fouchger/Castrarium/issues/332)) that waits for the owner.

## Alternatives considered

- **Keep the services feature as an option** (send requests to an external Radarr or Sonarr when one is configured).
  Rejected: it keeps a second way to do the same job, doubles the settings and test surface, and is what confused users
  about whether Castrarium replaces those programs.
- **Connect only for import** (read an existing Radarr or Sonarr library). Rejected for the same reason; folders are
  imported by Library Import from the files themselves.
