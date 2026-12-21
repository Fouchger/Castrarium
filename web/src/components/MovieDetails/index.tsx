// Significantly trimmed from upstream's 1179-line MovieDetails: no Rotten
// Tomatoes/IMDb ratings, trailer button, Radarr/Sonarr management, issue
// reporting, blocklist, watchlist, or streaming-provider list — those depend
// on subsystems this rewrite doesn't have yet. What's kept is the core
// flow: poster/backdrop, overview, genres, cast, request button and status,
// and the Recommendations/Similar sliders.
import Button from '@app/components/Common/Button';
import CachedImage from '@app/components/Common/CachedImage';
import ErrorPage from '@app/components/Common/ErrorPage';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import StatusBadgeMini from '@app/components/Common/StatusBadgeMini';
import MediaSlider from '@app/components/MediaSlider';
import PersonCard from '@app/components/PersonCard';
import RequestModal from '@app/components/RequestModal';
import Slider from '@app/components/Slider';
import { Permission, useUser } from '@app/hooks/useUser';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownTrayIcon } from '@heroicons/react/24/outline';
import { MediaStatus } from '@server/constants/media';
import type Media from '@server/entity/Media';
import { useRouter } from 'next/router';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.MovieDetails', {
  overview: 'Overview',
  overviewunavailable: 'Overview unavailable.',
  cast: 'Cast',
  recommendations: 'Recommendations',
  similar: 'Similar Titles',
  runtime: '{minutes} minutes',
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

interface MovieDetailsType {
  id: number;
  title: string;
  overview: string;
  posterPath?: string;
  backdropPath?: string;
  releaseDate?: string;
  runtime?: number;
  voteAverage: number;
  genres: Genre[];
  credits: { cast: Cast[] };
  mediaInfo?: Media;
}

const MovieDetails = () => {
  const intl = useIntl();
  const router = useRouter();
  const { hasPermission } = useUser();
  const [showRequestModal, setShowRequestModal] = useState(false);

  const { data: movie, error } = useSWR<MovieDetailsType>(
    router.query.movieId ? `/api/v1/movie/${router.query.movieId}` : null
  );

  if (!movie && !error) {
    return <LoadingSpinner />;
  }

  if (!movie) {
    return <ErrorPage statusCode={404} />;
  }

  const showRequestButton = hasPermission(
    [Permission.REQUEST, Permission.REQUEST_MOVIE],
    { type: 'or' }
  );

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
            {movie.genres.map((g) => (
              <span
                key={g.id}
                className="rounded-full bg-gray-700 px-3 py-1"
              >
                {g.name}
              </span>
            ))}
            {!!movie.runtime && (
              <span>
                {intl.formatMessage(messages.runtime, { minutes: movie.runtime })}
              </span>
            )}
          </div>
          <div className="mb-4 flex items-center justify-center gap-2 lg:justify-start">
            {movie.mediaInfo && movie.mediaInfo.status !== MediaStatus.UNKNOWN && (
              <StatusBadgeMini status={movie.mediaInfo.status} />
            )}
            {showRequestButton &&
              (!movie.mediaInfo || movie.mediaInfo.status === MediaStatus.UNKNOWN) && (
                <Button buttonType="primary" onClick={() => setShowRequestModal(true)}>
                  <ArrowDownTrayIcon />
                  <span>{intl.formatMessage(globalMessages.request)}</span>
                </Button>
              )}
          </div>
          <p className="max-w-3xl">
            {movie.overview || intl.formatMessage(messages.overviewunavailable)}
          </p>
        </div>
      </div>

      {movie.credits.cast.length > 0 && (
        <>
          <div className="slider-header">
            <div className="slider-title">
              <span>{intl.formatMessage(messages.cast)}</span>
            </div>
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
        hideWhenEmpty
      />
      <MediaSlider
        sliderKey="movie-similar"
        title={intl.formatMessage(messages.similar)}
        url={`/api/v1/movie/${movie.id}/similar`}
        hideWhenEmpty
      />
    </div>
  );
};

export default MovieDetails;
