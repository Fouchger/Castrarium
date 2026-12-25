#!/usr/bin/env bash
# Discover, and the read-only TMDB proxy endpoints behind movie/tv/person/
# collection pages. Uses Big Buck Bunny (TMDB movie 10378) and a couple of
# other well-known public IDs — safe, stable, won't collide with anything
# in a real library.
set -uo pipefail

readonly TEST_MOVIE_TMDB_ID=10378   # Big Buck Bunny
readonly TEST_TV_TMDB_ID=1399       # Game of Thrones (for read-only TV lookups)
readonly TEST_PERSON_TMDB_ID=287    # Brad Pitt
readonly TEST_COLLECTION_TMDB_ID=10 # Star Wars Collection

test_discover() {
  section "Discover & TMDB proxy endpoints"
  api_call GET "/discover/movies"
  api_call GET "/discover/tv"
  api_call GET "/discover/trending"
  api_call GET "/discover/genreslider/movie"
  api_call GET "/discover/genreslider/tv"
  api_call GET "/discover/watchlist"
  api_call GET "/discover/movies/studio/420"   # Marvel Studios
  api_call GET "/discover/tv/network/49"        # HBO

  api_call GET "/movie/$TEST_MOVIE_TMDB_ID"
  api_call GET "/movie/$TEST_MOVIE_TMDB_ID/recommendations"
  api_call GET "/movie/$TEST_MOVIE_TMDB_ID/similar"
  api_call GET "/movie/$TEST_MOVIE_TMDB_ID/ratingscombined"

  api_call GET "/tv/$TEST_TV_TMDB_ID"
  api_call GET "/tv/$TEST_TV_TMDB_ID/recommendations"
  api_call GET "/tv/$TEST_TV_TMDB_ID/similar"
  api_call GET "/tv/$TEST_TV_TMDB_ID/ratingscombined"
  api_call GET "/tv/$TEST_TV_TMDB_ID/season/1"

  api_call GET "/person/$TEST_PERSON_TMDB_ID"
  api_call GET "/person/$TEST_PERSON_TMDB_ID/combined_credits"

  api_call GET "/collection/$TEST_COLLECTION_TMDB_ID"
  api_call GET "/studio/420"    # Marvel Studios
  api_call GET "/keyword/818"   # "based on novel or book"

  api_call GET "/genres/movie"
  api_call GET "/genres/tv"
  api_call GET "/regions"
  api_call GET "/languages"
  api_call GET "/watchproviders/regions"
  api_call GET "/watchproviders/movies"
  api_call GET "/watchproviders/tv"
  api_call GET "/search/keyword?query=action"
  api_call GET "/search/company?query=marvel"
  api_call GET "/media"

  # Watchlist: remove only the entry this run created (409 = it was already there).
  api_call POST "/watchlist" "{\"tmdbId\":$TEST_MOVIE_TMDB_ID,\"mediaType\":\"movie\",\"title\":\"Big Buck Bunny\"}" '^(201|409)$'
  if [[ "$LAST_STATUS" == "201" ]]; then
    api_call DELETE "/watchlist/$TEST_MOVIE_TMDB_ID?mediaType=movie" '' '^204$'
  fi
}
