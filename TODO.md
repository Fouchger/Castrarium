# Castrarium to-do

- [ ] **Add Caddy as an optional reverse proxy (later).**
  - New `caddy` service in `docker-compose.yml` plus a `deploy/Caddyfile` that proxies to `castrarium:6969`.
  - Stop publishing 6969 on the app container (`expose` instead of `ports`) so Caddy is the only public entry.
  - Decide the public port first: Let's Encrypt only validates on 80/443. On 6969 it is plain HTTP, a local-CA certificate, or a DNS challenge.
  - The app already honours `X-Forwarded-Proto` (HSTS), so it needs no code change.
  - A working config was tested and rolled back on 2026-12-30: `caddy:2-alpine`, `admin off`, `encode zstd gzip`, `reverse_proxy castrarium:6969` with `health_uri /livez`, site address from `CASTRARIUM_SITE` (default `http://:6969`).

- [ ] **Replace the temporary TMDB API key with Castrarium's own.**
  - Today `internal/tmdb/defaultkey.go` holds the key published in the Seerr source, used when `CASTRARIUM_TMDB_API_KEY` is not set. Its rate limits are shared with Seerr and TMDB's terms tie a key to its owner.
  - Register a key at themoviedb.org, ship or document it, remove `TemporaryDefaultKey` and the startup warning, and add the key field to the metadata settings page (phase 4).

- [ ] **Replace the placeholder `web/static/login.html` with the real sign-in** (phase 1 of `docs/design/auth-and-first-run.md`), and add the matching `/setup` and `/resetpassword` pages. They reuse `css/auth.css` and `js/backdrop.js`.

- [ ] **SMTP mailer for password-reset and new-user e-mails** (implements `server.Mailer`; settings page in the notifications module). Until then reset uses `castrarium user set-password`.
- [ ] **Setup wizard with media-server sign-in** (phases 2 Jellyfin/Emby and 3 Plex). Replaces `castrarium user create-owner` as the normal first-run path.
- [ ] **Encrypt media-server tokens and the Jellyfin API key at rest** when those are first stored (design section 9, item 4).
- [ ] **Users, profile and general-settings pages** in the existing shell (the API exists; the screens do not).
