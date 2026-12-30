# Castrarium

One self-hosted application (Go + Docker) that brings together the request, library and automation modules of
Seerr, Radarr, Sonarr, Lidarr, Bazarr, Prowlarr, autobrr, cross-seed and qbit_manage. See `docs/design/`.

## Run

```powershell
Copy-Item .env.example .env      # then edit CASTRARIUM_APPDATA and the passwords
docker compose up -d --build
```

The app is at http://localhost:6969. Every container keeps its data in `${CASTRARIUM_APPDATA}/<application>`.

## First account (until media-server sign-in exists)

Sign-in with Jellyfin, Emby or Plex is designed (phases 2 and 3) but not built yet. Until then, create the first
administrator from the command line. It only works while there are no users, and the password is read from stdin:

```powershell
'a-long-password' | docker exec -i castrarium /castrarium user create-owner you@example.com
```

Reset a local password the same way (this is also the reset path until e-mail is configured):

```powershell
'a-new-long-password' | docker exec -i castrarium /castrarium user set-password you@example.com
```

## Settings worth knowing

| Variable | Meaning |
|---|---|
| `CASTRARIUM_TRUST_PROXY=true` | Believe `X-Forwarded-For`. Set only behind a reverse proxy you control; it drives per-IP sign-in limits. |
| `CASTRARIUM_TMDB_API_KEY` | TMDB key for the sign-in backdrops (a temporary shared key is used when unset). |
