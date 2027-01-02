#!/usr/bin/env bash
# Host half of the TorrentLeech checks (T-01 .. T-05): reads what the stub qBittorrent was asked for. Run AFTER torrentleech-sweep.js.
#   STUB=http://127.0.0.1:6991 bash torrentleech-checks.sh        (needs curl; the stub is stubs/qbt-stub.js)
# It sends nothing to the app. Fresh stub = fresh log: restart the stub before a run.
STUB="${STUB:-http://127.0.0.1:6991}"
pass=0; fail=0
ok()  { pass=$((pass+1)); echo "PASS $1"; }
bad() { fail=$((fail+1)); echo "FAIL $1 :: $2"; }
log=$(curl -s "$STUB/__log") || { echo "stub not reachable at $STUB"; exit 2; }
n() { printf '%s' "$log" | grep -o "$1" | wc -l | tr -d ' '; }
c=$(n '"p":"/api/v2/torrents/createCategory"')
[ "$c" = "6" ] && ok "T-01 exactly six categories were created in qBittorrent" || bad "T-01 exactly six categories were created" "createCategory called $c times"
missing=""
for app in radarr sonarr lidarr; do for k in download complete; do
  printf '%s' "$log" | grep -q "\"category\":\"torrentleech_${app}-${k}\"" || missing="$missing torrentleech_${app}-${k}"; done; done
[ -z "$missing" ] && ok "T-02 each torrentleech_{radarr,sonarr,lidarr}-{download,complete} was asked for" || bad "T-02 names" "missing:$missing"
printf '%s' "$log" | grep -q '"category":"torrentleech_radarr-download","savePath":"/data/downloads/torrentleech/download"' && printf '%s' "$log" | grep -q '"category":"torrentleech_lidarr-complete","savePath":"/data/downloads/torrentleech/complete-music"' && ok "T-03 the paths are /data/downloads/torrentleech/download and .../complete-movie|tv|music" || bad "T-03 paths" "see the log: $STUB/__log"
d=$(n 'removeCategories\|deleteTorrents\|/torrents/delete')
[ "$d" = "0" ] && ok "T-04 nothing was removed from qBittorrent (deleting the indexer removes no category)" || bad "T-04 nothing removed" "$d remove calls"
a=$(n '"p":"/api/v2/torrents/add"')
[ "$a" = "0" ] && ok "T-05 nothing was grabbed (no real search is possible without an account)" || bad "T-05 no grab" "$a add calls"
echo "passed $pass, failed $fail"; [ "$fail" = "0" ]
