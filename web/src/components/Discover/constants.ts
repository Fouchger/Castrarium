// FilterOptions is trimmed from upstream's zod-validated QueryFilterOptions
// (no zod dependency here) to the fields our backend's DiscoverOptions
// actually supports: sort, genre, release-date range, original language,
// and the keywords/watch-provider passthrough that already existed for the
// genre/studio/network browse pages. Upstream's runtime/vote-count sliders,
// studio/status/certification selectors and keyword/watch-provider
// autocomplete pickers are left out — they need TMDB search endpoints and
// selector components this rewrite doesn't have yet; this rewrite exposes
// keywords/watchProviders/watchRegion as plain text inputs instead.
import defineMessages from '@app/utils/defineMessages';
import type { ParsedUrlQuery } from 'querystring';

type AvailableColors =
  | 'black'
  | 'red'
  | 'darkred'
  | 'blue'
  | 'lightblue'
  | 'darkblue'
  | 'orange'
  | 'darkorange'
  | 'green'
  | 'lightgreen'
  | 'purple'
  | 'darkpurple'
  | 'yellow'
  | 'pink';

export const colorTones: Record<AvailableColors, [string, string]> = {
  red: ['991B1B', 'FCA5A5'],
  darkred: ['1F2937', 'F87171'],
  blue: ['032541', '01b4e4'],
  lightblue: ['1F2937', '60A5FA'],
  darkblue: ['1F2937', '2864d2'],
  orange: ['92400E', 'FCD34D'],
  lightgreen: ['065F46', '6EE7B7'],
  green: ['087d29', '21cb51'],
  purple: ['5B21B6', 'C4B5FD'],
  yellow: ['777e0d', 'e4ed55'],
  darkorange: ['552c01', 'd47c1d'],
  black: ['1F2937', 'D1D5DB'],
  pink: ['9D174D', 'F9A8D4'],
  darkpurple: ['480c8b', 'a96bef'],
};

export const genreColorMap: Record<number, [string, string]> = {
  0: colorTones.black,
  28: colorTones.red, // Action
  12: colorTones.darkpurple, // Adventure
  16: colorTones.blue, // Animation
  35: colorTones.orange, // Comedy
  80: colorTones.darkblue, // Crime
  99: colorTones.lightgreen, // Documentary
  18: colorTones.pink, // Drama
  10751: colorTones.yellow, // Family
  14: colorTones.lightblue, // Fantasy
  36: colorTones.orange, // History
  27: colorTones.black, // Horror
  10402: colorTones.blue, // Music
  9648: colorTones.purple, // Mystery
  10749: colorTones.pink, // Romance
  878: colorTones.lightblue, // Science Fiction
  10770: colorTones.red, // TV Movie
  53: colorTones.black, // Thriller
  10752: colorTones.darkred, // War
  37: colorTones.orange, // Western
  10759: colorTones.darkpurple, // Action & Adventure
  10762: colorTones.blue, // Kids
  10763: colorTones.black, // News
  10764: colorTones.darkorange, // Reality
  10765: colorTones.lightblue, // Sci-Fi & Fantasy
  10766: colorTones.pink, // Soap
  10767: colorTones.lightgreen, // Talk
  10768: colorTones.darkred, // War & Politics
};

export const sliderTitles = defineMessages('components.Discover', {
  recentrequests: 'Recent Requests',
  popularmovies: 'Popular Movies',
  populartv: 'Popular Series',
  upcomingtv: 'Upcoming Series',
  recentlyAdded: 'Recently Added',
  upcoming: 'Upcoming Movies',
  trending: 'Trending',
  plexwatchlist: 'Your Watchlist',
  moviegenres: 'Movie Genres',
  tvgenres: 'Series Genres',
  studios: 'Studios',
  networks: 'Networks',
  tmdbmoviekeyword: 'TMDB Movie Keyword',
  tmdbtvkeyword: 'TMDB Series Keyword',
  tmdbmoviegenre: 'TMDB Movie Genre',
  tmdbtvgenre: 'TMDB Series Genre',
  tmdbnetwork: 'TMDB Network',
  tmdbstudio: 'TMDB Studio',
  tmdbsearch: 'TMDB Search',
  tmdbmoviestreamingservices: 'TMDB Movie Streaming Services',
  tmdbtvstreamingservices: 'TMDB Series Streaming Services',
});

// Mirrors upstream's DiscoverSliderType enum (server/constants/discover.ts).
export enum DiscoverSliderType {
  RECENTLY_ADDED = 1,
  RECENT_REQUESTS,
  PLEX_WATCHLIST,
  TRENDING,
  POPULAR_MOVIES,
  MOVIE_GENRES,
  UPCOMING_MOVIES,
  STUDIOS,
  POPULAR_TV,
  TV_GENRES,
  UPCOMING_TV,
  NETWORKS,
  TMDB_MOVIE_KEYWORD,
  TMDB_MOVIE_GENRE,
  TMDB_TV_KEYWORD,
  TMDB_TV_GENRE,
  TMDB_SEARCH,
  TMDB_STUDIO,
  TMDB_NETWORK,
  TMDB_MOVIE_STREAMING_SERVICES,
  TMDB_TV_STREAMING_SERVICES,
}

export interface DiscoverSlider {
  id?: number;
  type: DiscoverSliderType;
  order: number;
  isBuiltIn?: boolean;
  enabled: boolean;
  title?: string;
  data?: string;
}

export const CUSTOM_SLIDER_TYPES = [
  DiscoverSliderType.TMDB_MOVIE_KEYWORD,
  DiscoverSliderType.TMDB_TV_KEYWORD,
  DiscoverSliderType.TMDB_MOVIE_GENRE,
  DiscoverSliderType.TMDB_TV_GENRE,
  DiscoverSliderType.TMDB_STUDIO,
  DiscoverSliderType.TMDB_NETWORK,
  DiscoverSliderType.TMDB_SEARCH,
  DiscoverSliderType.TMDB_MOVIE_STREAMING_SERVICES,
  DiscoverSliderType.TMDB_TV_STREAMING_SERVICES,
];

export interface FilterOptions {
  sortBy?: string;
  primaryReleaseDateGte?: string;
  primaryReleaseDateLte?: string;
  firstAirDateGte?: string;
  firstAirDateLte?: string;
  genre?: string;
  language?: string;
  keywords?: string;
  watchRegion?: string;
  watchProviders?: string;
}

const FILTER_KEYS: (keyof FilterOptions)[] = [
  'sortBy',
  'primaryReleaseDateGte',
  'primaryReleaseDateLte',
  'firstAirDateGte',
  'firstAirDateLte',
  'genre',
  'language',
  'keywords',
  'watchRegion',
  'watchProviders',
];

const firstValue = (v: string | string[] | undefined): string | undefined =>
  Array.isArray(v) ? v[0] : v;

export const prepareFilterValues = (
  inputValues: ParsedUrlQuery
): FilterOptions => {
  const filterValues: FilterOptions = {};
  FILTER_KEYS.forEach((key) => {
    const value = firstValue(inputValues[key]);
    if (value) {
      filterValues[key] = value;
    }
  });
  return filterValues;
};

export const countActiveFilters = (filterValues: FilterOptions): number => {
  const clonedFilters = Object.assign({}, filterValues);
  delete clonedFilters.sortBy;
  return Object.values(clonedFilters).filter(Boolean).length;
};
