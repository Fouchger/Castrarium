# IMDb non-commercial datasets

**What Castrarium uses:** `title.ratings.tsv.gz` (tconst, averageRating, numVotes) from https://datasets.imdbws.com/, downloaded by
each installation itself at most once a day and kept in its own database (`imdb_ratings`, issue #341). It is not bundled with
Castrarium and Castrarium does not redistribute it. It shows the IMDb rating and vote count of a movie.

**Terms as read on 2027-01-02** (https://data.imdb.com/non-commercial-datasets/, which https://developer.imdb.com/non-commercial-datasets/ redirects to):

- "Subsets of IMDb data are available for access to customers for personal and non-commercial use."
- "You can hold local copies of this data, and it is subject to our terms and conditions."
- The page points to IMDb's Non-Commercial Licensing and copyright/license pages for the conditions; those linked pages were
  **not read** for this note. Fouchger is asked to confirm that a self-hosted, personal-use, GPL-3.0 application is within them.

**Attribution** shown next to the rating and on Settings > General: "Information courtesy of IMDb (https://www.imdb.com). Used with permission."

**Off switch:** Settings > General > IMDb Ratings, or `CASTRARIUM_IMDB_RATINGS=off`. With it off nothing is downloaded.
