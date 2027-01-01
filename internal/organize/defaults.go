package organize

// The functions below use the apps' default settings. The server uses Naming, loaded from the database.

var (
	defSeries = Default("series")
	defMovie  = Default("movie")
	defMusic  = Default("music")
)

// Format expands a series format with the default settings.
func Format(format string, s Series, e Episode, quality string) string {
	return defSeries.Format(format, s, e, quality)
}

// SeasonFolder is the default folder of a season: "Season 1", and "Specials" for season 0.
func SeasonFolder(season int) string { return defSeries.SeasonFolderName(season) }

// EpisodeFile is EpisodeFile with the default settings.
func EpisodeFile(s Series, e Episode, quality, ext string, useSeasonFolder, daily bool) string {
	return defSeries.EpisodeFile(s, e, quality, ext, useSeasonFolder, daily)
}

// MovieName, MovieFile and MovieFolder use the default movie settings.
func MovieName(format string, m Movie, quality string) string {
	return defMovie.MovieName(format, m, quality)
}
func MovieFile(m Movie, quality, ext string) string { return defMovie.MovieFile(m, quality, ext) }
func MovieFolder(m Movie) string                    { return defMovie.MovieFolderName(m) }

// TrackPath and ArtistFolder use the default music settings.
func TrackPath(t Track, ext string) string { return defMusic.TrackPath(t, ext) }
func ArtistFolder(name string) string      { return defMusic.ArtistFolderName(name) }
