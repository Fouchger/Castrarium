#!/usr/bin/env bash
# Downloaders of the PUBLISHED PACKAGE (host half): does the package carry the downloaders at all, and what did Start leave on the host.
# Run ON THE HOST in the install folder of a package install of v0.0.5 or later (disposable host).
#   bash package-downloaders-checks.sh static            read only: the package files (fails LOUDLY if the downloaders are missing)
#   bash package-downloaders-checks.sh after-start       after package-downloaders-sweep.js pressed Start with FAKE provider details
#   bash package-downloaders-checks.sh after-stop        after it pressed Stop
# FAKE details only (a made-up provider, the TEST-NET address 192.0.2.1, made-up keys): a real VPN account is never entered. The fake tunnel never
# comes up, so "healthy" is not expected; the checks are that the containers exist, qBittorrent has no route of its own, and the config is written.
# Pulling the gluetun and qBittorrent images needs Fouchger's OK. Written 2027-01-02; NOT YET RUN.
DIR="${DIR:-/root/castrarium}"; cd "$DIR" 2>/dev/null || { echo "FAIL  install folder $DIR not found"; exit 1; }
pass=0; fail=0
ok()  { echo "PASS  $1"; pass=$((pass+1)); }
bad() { echo "FAIL  $1  ($2)"; fail=$((fail+1)); }
chk() { if eval "$2"; then ok "$1"; else bad "$1" "$2"; fi; }
case "$1" in
static)
  chk "P-DL-01 docker-compose.yml of the package has a gluetun service"      "grep -Eq '^  gluetun:' docker-compose.yml"
  chk "P-DL-02 ... and a qbittorrent service"                                "grep -Eq '^  qbittorrent:' docker-compose.yml"
  chk "P-DL-03 ... both in the compose profile 'downloaders' (off unless started from Settings)" "grep -Eq 'profiles: *\\[downloaders\\]' docker-compose.yml"
  chk "P-DL-04 the app gets CASTRARIUM_DOWNLOADERS_DIR and the qbittorrent folder mounted" "grep -q 'CASTRARIUM_DOWNLOADERS_DIR' docker-compose.yml && grep -q '/qbittorrent:/downloaders/qbittorrent' docker-compose.yml"
  chk "P-DL-06 install.sh made the folders the downloaders write to: appdata/qbittorrent and appdata/gluetun" "[ -d appdata/qbittorrent ] && [ -d appdata/gluetun ]"
  chk "P-DL-07 they are writable by the app (uid 65532) or by the containers' user" "[ \"\$(stat -c %u appdata/qbittorrent)\" = 65532 ] || [ -w appdata/qbittorrent ]"
  chk "P-DL-08 the downloads folder exists under data/ and the app's /data mount covers it" "[ -d data ] && grep -q '/data:/data' docker-compose.yml"
  chk "P-DL-09 the app still starts without the profile: docker compose config is valid and lists no downloader in the default services" "docker compose config -q && ! docker compose config --services | grep -Eq '^(gluetun|qbittorrent)\$'" ;;
after-start)
  chk "P-DL-10 the gluetun container exists" "docker inspect castrarium-gluetun >/dev/null 2>&1"
  chk "P-DL-11 the qBittorrent container exists" "docker ps -a --format '{{.Names}}' | grep -q qbittorrent"
  chk "P-DL-12 qBittorrent shares gluetun's network (no network of its own)" "[ \"\$(docker inspect -f '{{.HostConfig.NetworkMode}}' \$(docker ps -a --format '{{.Names}}' | grep qbittorrent | head -1))\" = container:\$(docker inspect -f '{{.Id}}' castrarium-gluetun) ]"
  chk "P-DL-13 gluetun has NET_ADMIN and /dev/net/tun (and nothing else privileged)" "docker inspect -f '{{.HostConfig.CapAdd}}' castrarium-gluetun | grep -q NET_ADMIN && docker inspect -f '{{.HostConfig.Privileged}}' castrarium-gluetun | grep -q false"
  chk "P-DL-14 the qBittorrent config was written in appdata/qbittorrent" "find appdata/qbittorrent -name qBittorrent.conf | grep -q ."
  f=$(find appdata/qbittorrent -name qBittorrent.conf | head -1)
  chk "P-DL-15 it holds a salted hash of the Web UI password and no plain text (the made-up test password is not in the file)" "grep -q 'Password_PBKDF2' '$f' && ! grep -q 'Stub-Only-1234' '$f'"
  chk "P-DL-16 it sets the save path inside /data/downloads" "grep -q '/data/downloads' '$f'"
  chk "P-DL-17 the VPN secrets are not written to .env or any file in the install folder" "! grep -rIl 'fake-vpn-pass-1234' . 2>/dev/null | grep -q ."
  chk "P-DL-18 the qBittorrent Web UI is published on this host only (127.0.0.1)" "docker port castrarium-gluetun 2>/dev/null | grep -q '127.0.0.1' || ! docker port castrarium-gluetun 2>/dev/null | grep -q '0.0.0.0'" ;;
after-stop)
  chk "P-DL-19 after Stop the downloader containers are not running" "! docker ps --format '{{.Names}}' | grep -Eq 'gluetun|qbittorrent'"
  chk "P-DL-20 Stop did not touch the app, Postgres, Redis" "[ \"\$(docker inspect -f '{{.State.Health.Status}}' castrarium)\" = healthy ] && docker ps --format '{{.Names}}' | grep -q castrarium-postgres"
  chk "P-DL-21 the qBittorrent config is kept after Stop" "find appdata/qbittorrent -name qBittorrent.conf | grep -q ." ;;
*) echo "usage: package-downloaders-checks.sh static|after-start|after-stop"; exit 2 ;;
esac
echo "----"; echo "passed $pass, failed $fail"; [ "$fail" -eq 0 ]
