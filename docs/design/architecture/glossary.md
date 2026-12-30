# Glossary

| Term | Meaning |
|---|---|
| Owner | The first user, created at first run. Has id 1 and the `ADMIN` permission. Cannot be deleted. |
| Media server | Plex, Jellyfin or Emby. Holds the identities Castrarium trusts. |
| Local user | A user with an email and password stored by Castrarium, for people without a media-server account. |
| First run | The state before `public.initialized` is set. Only `/setup` is reachable. |
| Initialised | First run finished. Setup-only behaviour is refused from then on. |
| Permission | A bit in an integer bitmask on the user. `ADMIN` passes every check. |
| Session | A signed-in browser, held in Redis with a 30-day sliding lifetime. |
| Quick Connect | Jellyfin sign-in by entering a code on an already signed-in device. Jellyfin only. |
| Solver | The sidecar container that gets past Cloudflare challenges for indexer features. |
| Seerr | The upstream request application whose behaviour Castrarium ports. |
| ADR | Architecture decision record: a short note of one decision and why. |
