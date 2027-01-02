#!/usr/bin/env bash
# Host half of the download checks. `setup` seeds the library rows the stub releases belong to (The Matrix TMDB 603, Breaking Bad TMDB 1396
# with two episodes) so no TMDB lookup is needed, and `verify` looks at the files on disk after downloads-sweep.js ran.
#   PG=t6-postgres DL=/path/to/host/downloads-folder OUT=/path/to/host/parent-of-movies-and-tv bash downloads-checks.sh setup|verify
# Defaults: PG=t6-postgres, OUT=. (movies in $OUT/movies, series in $OUT/tv, downloads in $OUT/dl). DISPOSABLE stack only.
PG="${PG:-t6-postgres}"; OUT="${OUT:-.}"
P() { docker exec "$PG" psql -U castrarium -qAtc "$1"; }
case "$1" in
setup)
  P "insert into library_movies(tmdb_id,title,sort_title,year,imdb_id) values (603,'The Matrix','matrix',1999,'tt0133093') on conflict do nothing"
  P "insert into library_series(tmdb_id,tvdb_id,title,sort_title,year) values (1396,81189,'Breaking Bad','breaking bad',2008) on conflict do nothing"
  S=$(P "select id from library_series where tmdb_id=1396")
  P "insert into library_seasons(series_id,season_number) values ($S,1) on conflict do nothing"
  P "insert into library_episodes(series_id,season_number,episode_number,title,air_date) values ($S,1,1,'Pilot','2008-01-20'),($S,1,2,'Cat''s in the Bag...','2008-01-27') on conflict do nothing"
  echo "seeded" ;;
verify)
  pass=0; fail=0; ok() { pass=$((pass+1)); echo "PASS $1"; }; bad() { fail=$((fail+1)); echo "FAIL $1 :: $2"; }
  m=$(find "$OUT/movies" -type f -name '*.mkv' 2>/dev/null | head -1); t=$(find "$OUT/tv" -type f -name '*.mkv' 2>/dev/null | head -1)
  [[ "$m" == *"The Matrix (1999) (tt0133093)/The Matrix (1999) Bluray-1080p.mkv" ]] && ok "H-01 the movie is in its own folder, named Title (Year) (imdb) / Title (Year) Quality" || bad "H-01 movie file name" "$m"
  [[ "$t" == *"Breaking Bad/Season 1/Breaking Bad - S01E01 - Pilot HDTV-720p.mkv" ]] && ok "H-02 the episode is in Series/Season 1 with the episode title and quality" || bad "H-02 episode file name" "$t"
  n=$(find "$OUT/dl" -type f -name '*.mkv' | wc -l | tr -d ' ')
  [ "$n" -ge 2 ] && ok "H-03 the downloaded files are still in the download folder (copy, not move)" || bad "H-03 source kept" "$n files left"
  echo "passed $pass, failed $fail"; [ "$fail" = 0 ] ;;
*) echo "usage: downloads-checks.sh setup|verify"; exit 2 ;;
esac
