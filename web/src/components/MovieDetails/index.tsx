// Significantly trimmed from upstream's 1179-line MovieDetails: no Radarr/
// Sonarr management, issue reporting, or blocklist — those depend on
// subsystems this rewrite doesn't have yet. Rotten Tomatoes
// scores use the same approach upstream does (an unofficial RT search
// endpoint, see internal/ratings/rottentomatoes.go) and need no setup.
// IMDb scores come from OMDb (omdbapi.com) instead of upstream's Radarr/
// Sonarr IMDb proxy, since this rewrite has neither — the IMDb badge
// simply doesn't appear until OMDB_API_KEY is configured. Every link
// upstream makes clickable here does the same: genres, studios, crew names (-> person
// page), "View Full Crew" (-> full-crew page), keywords (-> keyword-
// filtered discover) and the collection banner (-> collection page) all
// point at real pages/filters this rewrite now has. What's kept: poster/
// backdrop, tagline, overview, genres, certification, crew, keywords,
// collection banner, the full facts panel (status/release date/revenue/
// budget/language/country/studios/streaming providers), cast, trailer
// button, request button and status, and the Recommendations/Similar
// sliders.
import Spinner from '@app/assets/spinner.svg';
import Button from '@app/components/Common/Button';
import CachedImage from '@app/components/Common/CachedImage';
import ErrorPage from '@app/components/Common/ErrorPage';
import ExternalLinkBlock from '@app/components/ExternalLinkBlock';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import StatusBadgeMini from '@app/components/Common/StatusBadgeMini';
import MediaSlider from '@app/components/MediaSlider';
import PersonCard from '@app/components/PersonCard';
import RequestModal from '@app/components/RequestModal';
import Slider from '@app/components/Slider';
import { SettingsContext } from '@app/context/SettingsContext';
import useToasts from '@app/hooks/useToasts';
import { Permission, useUser, UserType } from '@app/hooks/useUser';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { formatRuntime } from '@app/utils/dateFormat';
import {
  ArrowDownTrayIcon,
  ArrowRightCircleIcon,
  FilmIcon,
  MinusCircleIcon,
  StarIcon,
} from '@heroicons/react/24/outline';
import axios from 'axios';
import { countries } from 'country-flag-icons';
import { MediaStatus, MediaType } from '@server/constants/media';
import type Media from '@server/entity/Media';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { useContext, useEffect, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR, { mutate } from 'swr';

const messages = defineMessages('components.MovieDetails', {
  overview: 'Overview',
  overviewunavailable: 'Overview unavailable.',
  cast: 'Cast',
  recommendations: 'Recommendations',
  similar: 'Similar Titles',
  watchtrailer: 'Watch Trailer',
  status: 'Status',
  releasedate:
    '{releaseCount, plural, one {Release Date} other {Release Dates}}',
  revenue: 'Revenue',
  budget: 'Budget',
  originallanguage: 'Original Language',
  productioncountries:
    'Production {countryCount, plural, one {Country} other {Countries}}',
  studio: '{studioCount, plural, one {Studio} other {Studios}}',
  streamingproviders: 'Currently Streaming On',
  tmdbuserscore: 'TMDB User Score',
  viewfullcrew: 'View Full Crew',
  rtcriticsscore: 'Rotten Tomatoes Tomatometer',
  rtaudiencescore: 'Rotten Tomatoes Audience Score',
  imdbuserscore: 'IMDb User Score ({formattedCount} votes)',
  addtowatchlist: 'Add To Watchlist',
  removefromwatchlist: 'Remove From Watchlist',
  watchlistSuccess: '<strong>{title}</strong> added to watchlist successfully!',
  watchlistDeleted: '<strong>{title}</strong> removed from watchlist successfully!',
  watchlistError: 'Something went wrong. Please try again.',
});

interface Genre {
  id: number;
  name: string;
}

interface Cast {
  id: number;
  name: string;
  character: string;
  profilePath?: string;
}

interface Crew {
  id: number;
  name: string;
  job: string;
}

interface Keyword {
  id: number;
  name: string;
}

interface ProductionCompany {
  id: number;
  name: string;
  logoPath?: string;
}

interface WatchProvider {
  id: number;
  name: string;
  logoPath?: string;
}

interface RTRating {
  url: string;
  criticsRating: 'Certified Fresh' | 'Fresh' | 'Rotten';
  criticsScore: number;
  audienceRating?: 'Upright' | 'Spilled';
  audienceScore?: number;
}

interface IMDbRating {
  url: string;
  criticsScore: number;
  criticsScoreCount: number;
}

interface RatingResponse {
  rt?: RTRating;
  imdb?: IMDbRating;
}

interface MovieDetailsType {
  id: number;
  title: string;
  overview: string;
  tagline?: string;
  status: string;
  posterPath?: string;
  backdropPath?: string;
  releaseDate?: string;
  runtime?: number;
  budget: number;
  revenue: number;
  originalLanguage: string;
  productionCountries: { iso_3166_1: string; name: string }[];
  voteAverage: number;
  genres: Genre[];
  productionCompanies: ProductionCompany[];
  credits: { cast: Cast[]; crew: Crew[] };
  keywords: Keyword[];
  collection?: {
    id: number;
    name: string;
    posterPath?: string;
    backdropPath?: string;
  };
  certification?: string;
  trailerKey?: string;
  watchProviders: WatchProvider[];
  imdbId?: string;
  mediaInfo?: Media;
  onUserWatchlist?: boolean;
}

// Matches upstream's sortCrewPriority (src/utils/creditHelpers.ts).
const CREW_JOB_PRIORITY = [
  'Director',
  'Creator',
  'Screenplay',
  'Writer',
  'Composer',
  'Editor',
  'Producer',
  'Co-Producer',
  'Executive Producer',
  'Animation',
];

function sortCrewPriority(crew: Crew[]): Crew[] {
  return crew
    .filter((person) => CREW_JOB_PRIORITY.includes(person.job))
    .sort(
      (a, b) =>
        CREW_JOB_PRIORITY.indexOf(a.job) - CREW_JOB_PRIORITY.indexOf(b.job)
    );
}

const MovieDetails = () => {
  const intl = useIntl();
  const router = useRouter();
  const { addToast } = useToasts();
  const { hasPermission, user } = useUser();
  const { currentSettings } = useContext(SettingsContext);
  const [showRequestModal, setShowRequestModal] = useState(false);
  const [isWatchlistUpdating, setIsWatchlistUpdating] = useState(false);

  const { data: movie, error } = useSWR<MovieDetailsType>(
    router.query.movieId ? `/api/v1/movie/${router.query.movieId}` : null
  );
  const { data: ratingData } = useSWR<RatingResponse>(
    router.query.movieId
      ? `/api/v1/movie/${router.query.movieId}/ratingscombined`
      : null
  );
  const [toggleWatchlist, setToggleWatchlist] = useState<boolean>(
    !movie?.onUserWatchlist
  );

  // `movie` is still undefined on the first render (before useSWR's data
  // arrives), so the useState initializer above always seeds this from
  // `!undefined`, i.e. "show Add", no matter what onUserWatchlist turns
  // out to be — resync once the real value loads (#292).
  useEffect(() => {
    setToggleWatchlist(!movie?.onUserWatchlist);
  }, [movie?.onUserWatchlist]);

  if (!movie && !error) {
    return <LoadingSpinner />;
  }

  if (!movie) {
    return <ErrorPage statusCode={404} />;
  }

  const onClickWatchlistBtn = async (): Promise<void> => {
    setIsWatchlistUpdating(true);
    try {
      await axios.post('/api/v1/watchlist', {
        tmdbId: movie.id,
        mediaType: MediaType.MOVIE,
        title: movie.title,
      });
      mutate('/api/v1/discover/watchlist');
      addToast(
        <span>
          {intl.formatMessage(messages.watchlistSuccess, {
            title: movie.title,
            strong: (msg: React.ReactNode) => <strong>{msg}</strong>,
          })}
        </span>,
        { appearance: 'success', autoDismiss: true }
      );
    } catch {
      addToast(intl.formatMessage(messages.watchlistError), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setIsWatchlistUpdating(false);
      setToggleWatchlist((prevState) => !prevState);
    }
  };

  const onClickDeleteWatchlistBtn = async (): Promise<void> => {
    setIsWatchlistUpdating(true);
    try {
      await axios.delete(
        `/api/v1/watchlist/${movie.id}?mediaType=${MediaType.MOVIE}`
      );
      mutate('/api/v1/discover/watchlist');
      addToast(
        <span>
          {intl.formatMessage(messages.watchlistDeleted, {
            title: movie.title,
            strong: (msg: React.ReactNode) => <strong>{msg}</strong>,
          })}
        </span>,
        { appearance: 'info', autoDismiss: true }
      );
    } catch {
      addToast(intl.formatMessage(messages.watchlistError), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setIsWatchlistUpdating(false);
      setToggleWatchlist((prevState) => !prevState);
    }
  };

  const showRequestButton = hasPermission(
    [Permission.REQUEST, Permission.REQUEST_MOVIE],
    { type: 'or' }
  );

  const sortedCrew = sortCrewPriority(movie.credits.crew ?? []);

  return (
    <div>
      <PageTitle title={movie.title} />
      <RequestModal
        show={showRequestModal}
        type="movie"
        tmdbId={movie.id}
        onCancel={() => setShowRequestModal(false)}
        onComplete={() => setShowRequestModal(false)}
      />
      {movie.backdropPath && (
        <div className="absolute left-0 right-0 top-0 -z-10 h-96">
          <div className="absolute inset-0">
            <CachedImage
              type="tmdb"
              alt=""
              src={`https://image.tmdb.org/t/p/w1920_and_h800_multi_faces${movie.backdropPath}`}
              style={{ width: '100%', height: '100%', objectFit: 'cover' }}
              fill
            />
          </div>
          <div
            className="absolute inset-0"
            style={{
              backgroundImage:
                'linear-gradient(180deg, rgba(17, 24, 39, 0.47) 0%, rgb(17, 24, 39) 100%)',
            }}
          />
        </div>
      )}
      <div className="mt-4 flex flex-col items-center pt-4 lg:flex-row lg:items-start">
        <div className="relative mb-6 mr-0 w-32 flex-shrink-0 overflow-hidden rounded shadow md:mb-0 md:mr-6 md:w-44">
          <CachedImage
            type="tmdb"
            src={
              movie.posterPath
                ? `https://image.tmdb.org/t/p/w600_and_h900_bestv2${movie.posterPath}`
                : '/images/castrarium_poster_not_found_logo_top.png'
            }
            alt=""
            sizes="100vw"
            style={{ width: '100%', height: 'auto' }}
            width={600}
            height={900}
          />
        </div>
        <div className="text-center text-gray-300 lg:text-left">
          <h1 className="text-3xl text-white md:text-4xl">
            {movie.title}{' '}
            {movie.releaseDate && (
              <span className="text-2xl text-gray-400">
                ({movie.releaseDate.slice(0, 4)})
              </span>
            )}
          </h1>
          <div className="mt-1 mb-2 flex flex-wrap items-center justify-center gap-2 text-sm lg:justify-start">
            {movie.certification && (
              <span className="rounded-md border border-gray-400 px-1 py-0 text-gray-300">
                {movie.certification}
              </span>
            )}
            {movie.genres.map((g) => (
              <Link
                href={`/discover/movies?genre=${g.id}`}
                key={g.id}
                className="rounded-full bg-gray-700 px-3 py-1 hover:bg-gray-600"
              >
                {g.name}
              </Link>
            ))}
            {!!movie.runtime && (
              <span>
                {formatRuntime(movie.runtime, currentSettings.uiSettings.movieRuntimeFormat)}
              </span>
            )}
          </div>
          <div className="mb-4 flex flex-wrap items-center justify-center gap-2 lg:justify-start">
            {movie.mediaInfo && movie.mediaInfo.status !== MediaStatus.UNKNOWN && (
              <StatusBadgeMini status={movie.mediaInfo.status} />
            )}
            {movie.trailerKey && (
              <Button
                as="a"
                href={`https://www.youtube.com/watch?v=${movie.trailerKey}`}
                target="_blank"
                rel="noreferrer"
                buttonType="ghost"
              >
                <FilmIcon />
                <span>{intl.formatMessage(messages.watchtrailer)}</span>
              </Button>
            )}
            {showRequestButton &&
              (!movie.mediaInfo || movie.mediaInfo.status === MediaStatus.UNKNOWN) && (
                <Button buttonType="primary" onClick={() => setShowRequestModal(true)}>
                  <ArrowDownTrayIcon />
                  <span>{intl.formatMessage(globalMessages.request)}</span>
                </Button>
              )}
            {movie.mediaInfo?.status !== MediaStatus.BLOCKLISTED &&
              user?.userType !== UserType.PLEX &&
              (toggleWatchlist ? (
                <Button buttonType="ghost" onClick={onClickWatchlistBtn}>
                  {isWatchlistUpdating ? (
                    <Spinner />
                  ) : (
                    <StarIcon className="text-amber-300" />
                  )}
                  <span>{intl.formatMessage(messages.addtowatchlist)}</span>
                </Button>
              ) : (
                <Button onClick={onClickDeleteWatchlistBtn}>
                  {isWatchlistUpdating ? <Spinner /> : <MinusCircleIcon />}
                  <span>{intl.formatMessage(messages.removefromwatchlist)}</span>
                </Button>
              ))}
          </div>
        </div>
      </div>

      <div className="media-overview">
        <div className="media-overview-left">
          {movie.tagline && <div className="tagline">{movie.tagline}</div>}
          <h2>{intl.formatMessage(messages.overview)}</h2>
          <p>
            {movie.overview || intl.formatMessage(messages.overviewunavailable)}
          </p>
          {sortedCrew.length > 0 && (
            <>
              <ul className="media-crew">
                {sortedCrew.slice(0, 6).map((person) => (
                  <li key={`crew-${person.job}-${person.id}`}>
                    <span>{person.job}</span>
                    <Link
                      href={`/person/${person.id}`}
                      className="font-normal text-gray-600 hover:underline dark:text-gray-400"
                    >
                      {person.name}
                    </Link>
                  </li>
                ))}
              </ul>
              <div className="mt-4 flex justify-end">
                <Link
                  href={`/movie/${movie.id}/crew`}
                  className="flex items-center text-gray-600 transition duration-300 hover:text-gray-900 dark:text-gray-400 dark:hover:text-gray-100"
                >
                  <span>{intl.formatMessage(messages.viewfullcrew)}</span>
                  <ArrowRightCircleIcon className="ml-1.5 inline-block h-5 w-5" />
                </Link>
              </div>
            </>
          )}
          {movie.keywords.length > 0 && (
            <div className="mt-6">
              {movie.keywords.map((keyword) => (
                <Link
                  href={`/discover/movies?keywords=${keyword.id}`}
                  key={`keyword-id-${keyword.id}`}
                  className="mb-2 mr-2 inline-flex items-center rounded-full border border-gray-300 px-3 py-1 text-xs text-gray-700 last:mr-0 hover:bg-gray-200 dark:border-gray-600 dark:text-gray-300 dark:hover:bg-gray-700"
                >
                  {keyword.name}
                </Link>
              ))}
            </div>
          )}
        </div>
        <div className="media-overview-right">
          {movie.collection && (
            <div className="mb-6">
              <Link href={`/collection/${movie.collection.id}`}>
                <div className="group relative z-0 scale-100 transform-gpu cursor-pointer overflow-hidden rounded-lg bg-gray-800 bg-cover bg-center shadow-md ring-1 ring-gray-700 transition duration-300 hover:scale-105 hover:ring-gray-500">
                  {movie.collection.backdropPath && (
                    <div className="absolute inset-0 z-0">
                      <CachedImage
                        type="tmdb"
                        src={`https://image.tmdb.org/t/p/w1440_and_h320_multi_faces${movie.collection.backdropPath}`}
                        alt=""
                        style={{ width: '100%', height: '100%', objectFit: 'cover' }}
                        fill
                      />
                      <div
                        className="absolute inset-0"
                        style={{
                          backgroundImage:
                            'linear-gradient(180deg, rgba(31, 41, 55, 0.47) 0%, rgba(31, 41, 55, 0.80) 100%)',
                        }}
                      />
                    </div>
                  )}
                  <div className="relative z-10 flex h-full items-center justify-between p-4 text-gray-200 transition duration-300 group-hover:text-white">
                    <div>{movie.collection.name}</div>
                    <Button buttonSize="sm">
                      {intl.formatMessage(globalMessages.view)}
                    </Button>
                  </div>
                </div>
              </Link>
            </div>
          )}
          <div className="media-facts">
            {(!!movie.voteAverage || ratingData?.rt || ratingData?.imdb) && (
              <div className="media-ratings">
                {ratingData?.rt &&
                  typeof ratingData.rt.criticsScore === 'number' && (
                    <a
                      href={ratingData.rt.url}
                      target="_blank"
                      rel="noreferrer"
                      className="media-rating"
                      title={intl.formatMessage(messages.rtcriticsscore)}
                    >
                      {/* eslint-disable-next-line @next/next/no-img-element */}
                      <img
                        src={
                          ratingData.rt.criticsRating === 'Rotten'
                            ? '/rt_rotten.svg'
                            : '/rt_fresh.svg'
                        }
                        alt="Rotten Tomatoes"
                        className="w-6"
                      />
                      <span>{ratingData.rt.criticsScore}%</span>
                    </a>
                  )}
                {ratingData?.rt?.audienceRating &&
                  !!ratingData.rt.audienceScore && (
                    <a
                      href={ratingData.rt.url}
                      target="_blank"
                      rel="noreferrer"
                      className="media-rating"
                      title={intl.formatMessage(messages.rtaudiencescore)}
                    >
                      {/* eslint-disable-next-line @next/next/no-img-element */}
                      <img
                        src={
                          ratingData.rt.audienceRating === 'Spilled'
                            ? '/rt_aud_rotten.svg'
                            : '/rt_aud_fresh.svg'
                        }
                        alt="Rotten Tomatoes Audience"
                        className="w-6"
                      />
                      <span>{ratingData.rt.audienceScore}%</span>
                    </a>
                  )}
                {ratingData?.imdb && (
                  <a
                    href={ratingData.imdb.url}
                    target="_blank"
                    rel="noreferrer"
                    className="media-rating"
                    title={intl.formatMessage(messages.imdbuserscore, {
                      formattedCount: intl.formatNumber(
                        ratingData.imdb.criticsScoreCount,
                        {
                          notation: 'compact',
                          compactDisplay: 'short',
                          maximumFractionDigits: 1,
                        }
                      ),
                    })}
                  >
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img
                      src="/imdb_logo.svg"
                      alt="IMDb"
                      className="mr-1 w-6"
                    />
                    <span>{ratingData.imdb.criticsScore}</span>
                  </a>
                )}
                {!!movie.voteAverage && (
                  <a
                    href={`https://www.themoviedb.org/movie/${movie.id}`}
                    target="_blank"
                    rel="noreferrer"
                    className="media-rating"
                    title={intl.formatMessage(messages.tmdbuserscore)}
                  >
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img src="/tmdb_logo.svg" alt="TMDB" className="mr-1 w-6" />
                    <span>{Math.round(movie.voteAverage * 10)}%</span>
                  </a>
                )}
              </div>
            )}
            <div className="media-fact">
              <span>{intl.formatMessage(messages.status)}</span>
              <span className="media-fact-value">{movie.status}</span>
            </div>
            {movie.releaseDate && (
              <div className="media-fact">
                <span>
                  {intl.formatMessage(messages.releasedate, { releaseCount: 1 })}
                </span>
                <span className="media-fact-value">
                  {intl.formatDate(movie.releaseDate, {
                    year: 'numeric',
                    month: 'long',
                    day: 'numeric',
                    timeZone: 'UTC',
                  })}
                </span>
              </div>
            )}
            {movie.revenue > 0 && (
              <div className="media-fact">
                <span>{intl.formatMessage(messages.revenue)}</span>
                <span className="media-fact-value">
                  {intl.formatNumber(movie.revenue, { currency: 'USD', style: 'currency' })}
                </span>
              </div>
            )}
            {movie.budget > 0 && (
              <div className="media-fact">
                <span>{intl.formatMessage(messages.budget)}</span>
                <span className="media-fact-value">
                  {intl.formatNumber(movie.budget, { currency: 'USD', style: 'currency' })}
                </span>
              </div>
            )}
            {movie.originalLanguage && (
              <div className="media-fact">
                <span>{intl.formatMessage(messages.originallanguage)}</span>
                <span className="media-fact-value">
                  {intl.formatDisplayName(movie.originalLanguage, {
                    type: 'language',
                    fallback: 'none',
                  }) ?? movie.originalLanguage}
                </span>
              </div>
            )}
            {movie.productionCountries.length > 0 && (
              <div className="media-fact">
                <span>
                  {intl.formatMessage(messages.productioncountries, {
                    countryCount: movie.productionCountries.length,
                  })}
                </span>
                <span className="media-fact-value">
                  {movie.productionCountries.map((c) => (
                    <span
                      className="flex items-center justify-end"
                      key={`prodcountry-${c.iso_3166_1}`}
                    >
                      {countries.includes(c.iso_3166_1) && (
                        <span
                          className={`mr-1.5 text-xs leading-5 flag:${c.iso_3166_1}`}
                        />
                      )}
                      <span>
                        {intl.formatDisplayName(c.iso_3166_1, {
                          type: 'region',
                          fallback: 'none',
                        }) ?? c.name}
                      </span>
                    </span>
                  ))}
                </span>
              </div>
            )}
            {movie.productionCompanies.length > 0 && (
              <div className="media-fact">
                <span>
                  {intl.formatMessage(messages.studio, {
                    studioCount: movie.productionCompanies.length,
                  })}
                </span>
                <span className="media-fact-value">
                  {movie.productionCompanies.map((s) => (
                    <Link
                      href={`/discover/movies/studio/${s.id}`}
                      className="block hover:underline"
                      key={`studio-${s.id}`}
                    >
                      {s.name}
                    </Link>
                  ))}
                </span>
              </div>
            )}
            {movie.watchProviders.length > 0 && (
              <div className="media-fact flex-col gap-1">
                <span>{intl.formatMessage(messages.streamingproviders)}</span>
                <span className="media-fact-value flex flex-row flex-wrap gap-5">
                  {movie.watchProviders.map((p) => (
                    <span
                      className="opacity-50 transition duration-300 hover:opacity-100"
                      key={`provider-${p.id}`}
                      title={p.name}
                    >
                      <CachedImage
                        type="tmdb"
                        src={`https://image.tmdb.org/t/p/w45${p.logoPath}`}
                        alt={p.name}
                        width={32}
                        height={32}
                        className="rounded-md"
                      />
                    </span>
                  ))}
                </span>
              </div>
            )}
            <div className="media-fact">
              <ExternalLinkBlock
                mediaType="movie"
                tmdbId={movie.id}
                imdbId={movie.imdbId}
                rtUrl={ratingData?.rt?.url}
              />
            </div>
          </div>
        </div>
      </div>

      {movie.credits.cast.length > 0 && (
        <>
          <div className="slider-header">
            <Link
              href={`/movie/${movie.id}/cast`}
              className="slider-title"
            >
              <span>{intl.formatMessage(messages.cast)}</span>
              <ArrowRightCircleIcon />
            </Link>
          </div>
          <Slider
            sliderKey="cast"
            isLoading={false}
            items={movie.credits.cast.slice(0, 20).map((person) => (
              <PersonCard
                key={`cast-${person.id}`}
                personId={person.id}
                name={person.name}
                subName={person.character}
                profilePath={person.profilePath}
              />
            ))}
          />
        </>
      )}

      <MediaSlider
        sliderKey="movie-recommendations"
        title={intl.formatMessage(messages.recommendations)}
        url={`/api/v1/movie/${movie.id}/recommendations`}
        linkUrl={`/movie/${movie.id}/recommendations`}
        hideWhenEmpty
      />
      <MediaSlider
        sliderKey="movie-similar"
        title={intl.formatMessage(messages.similar)}
        url={`/api/v1/movie/${movie.id}/similar`}
        linkUrl={`/movie/${movie.id}/similar`}
        hideWhenEmpty
      />
    </div>
  );
};

export default MovieDetails;
