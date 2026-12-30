# Castrarium: published package

This branch holds only what you need to **run** Castrarium. There is no source code here: development happens
on the `dev` branch and in feature branches. Do not commit to this branch directly. It is updated only when a
release is approved by the administrator.

## Run

```powershell
Copy-Item .env.example .env      # then edit CASTRARIUM_APPDATA and the passwords
docker compose up -d
```

The app is at http://localhost:6969. Every container keeps its data in `${CASTRARIUM_APPDATA}/<application>`.
Pin a release with `CASTRARIUM_VERSION=<tag>` in `.env` (default `latest`). The anti-bot sidecar is optional:
`docker compose --profile solver up -d`.

## First account

```powershell
'a-long-password' | docker exec -i castrarium /castrarium user create-owner you@example.com
```
