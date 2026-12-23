// Trimmed from upstream only in how the icons are loaded (plain <img> tags
// against web/public/service_*.svg, matching this rewrite's existing
// pattern for tmdb_logo.svg, rather than upstream's SVGR component
// imports) — every link upstream shows is kept: TMDB, TVDB (TV only),
// IMDb, Rotten Tomatoes, Trakt, Simkl, Letterboxd (movies only), and a
// Plex/Emby/Jellyfin icon once mediaUrl is available (not yet produced by
// this rewrite's backend).
type ExternalLinkType = 'movie' | 'tv' | 'person';

interface ExternalLinkBlockProps {
  mediaType: ExternalLinkType;
  tmdbId?: number;
  tvdbId?: number;
  imdbId?: string;
  rtUrl?: string;
  mediaUrl?: string;
}

const ExternalLinkBlock = ({
  mediaType,
  tmdbId,
  tvdbId,
  imdbId,
  rtUrl,
  mediaUrl,
}: ExternalLinkBlockProps) => {
  return (
    <div className="flex w-full items-center justify-center space-x-2 sm:space-x-5">
      {mediaUrl && (
        <a
          href={mediaUrl}
          className="w-12 opacity-50 transition duration-300 hover:opacity-100"
          target="_blank"
          rel="noreferrer"
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src="/service_plex.svg" alt="Plex" />
        </a>
      )}
      {tmdbId && (
        <a
          href={`https://www.themoviedb.org/${mediaType}/${tmdbId}`}
          className="w-8 opacity-50 transition duration-300 hover:opacity-100"
          target="_blank"
          rel="noreferrer"
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src="/service_tmdb.svg" alt="TMDB" />
        </a>
      )}
      {tvdbId && mediaType === 'tv' && (
        <a
          href={`http://www.thetvdb.com/?tab=series&id=${tvdbId}`}
          className="w-9 opacity-50 transition duration-300 hover:opacity-100"
          target="_blank"
          rel="noreferrer"
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src="/service_tvdb.svg" alt="TheTVDB" />
        </a>
      )}
      {imdbId && mediaType !== 'person' && (
        <a
          href={`https://www.imdb.com/title/${imdbId}`}
          className="w-8 opacity-50 transition duration-300 hover:opacity-100"
          target="_blank"
          rel="noreferrer"
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src="/service_imdb.svg" alt="IMDb" />
        </a>
      )}
      {imdbId && mediaType === 'person' && (
        <a
          href={`https://www.imdb.com/name/${imdbId}`}
          className="w-8 opacity-50 transition duration-300 hover:opacity-100"
          target="_blank"
          rel="noreferrer"
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src="/service_imdb.svg" alt="IMDb" />
        </a>
      )}
      {rtUrl && (
        <a
          href={rtUrl}
          className="w-14 opacity-50 transition duration-300 hover:opacity-100"
          target="_blank"
          rel="noreferrer"
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src="/service_rt.svg" alt="Rotten Tomatoes" />
        </a>
      )}
      {imdbId && mediaType !== 'person' && (
        <a
          href={`https://trakt.tv/${
            mediaType === 'movie' ? 'movies' : 'shows'
          }/${imdbId}`}
          className="w-8 opacity-50 transition duration-300 hover:opacity-100"
          target="_blank"
          rel="noreferrer"
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src="/service_trakt.svg" alt="Trakt" />
        </a>
      )}
      {imdbId && mediaType !== 'person' && (
        <a
          href={`https://api.simkl.com/redirect?to=Simkl&imdb=${encodeURIComponent(
            imdbId
          )}`}
          aria-label="Simkl"
          className="w-8 opacity-50 transition duration-300 hover:opacity-100"
          target="_blank"
          rel="noreferrer"
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src="/service_simkl.svg" alt="Simkl" />
        </a>
      )}
      {tmdbId && mediaType === 'movie' && (
        <a
          href={`https://letterboxd.com/tmdb/${tmdbId}`}
          className="w-8 opacity-50 transition duration-300 hover:opacity-100"
          target="_blank"
          rel="noreferrer"
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src="/service_letterboxd.svg" alt="Letterboxd" />
        </a>
      )}
    </div>
  );
};

export default ExternalLinkBlock;
