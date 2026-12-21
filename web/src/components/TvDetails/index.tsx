// Trimmed the same way as MovieDetails — see its header comment.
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

const messages = defineMessages('components.TvDetails', {
  overview: 'Overview',
  overviewunavailable: 'Overview unavailable.',
  cast: 'Cast',
  recommendations: 'Recommendations',
  similar: 'Similar Series',
  seasons: '{seasonCount, plural, one {# Season} other {# Seasons}}',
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

interface TvDetailsType {
  id: number;
  name: string;
  overview: string;
  posterPath?: string;
  backdropPath?: string;
  firstAirDate?: string;
  voteAverage: number;
  genres: Genre[];
  seasons: { seasonNumber: number }[];
  credits: { cast: Cast[] };
  mediaInfo?: Media;
}

const TvDetails = () => {
  const intl = useIntl();
  const router = useRouter();
  const { hasPermission } = useUser();
  const [showRequestModal, setShowRequestModal] = useState(false);

  const { data: tv, error } = useSWR<TvDetailsType>(
    router.query.tvId ? `/api/v1/tv/${router.query.tvId}` : null
  );

  if (!tv && !error) {
    return <LoadingSpinner />;
  }

  if (!tv) {
    return <ErrorPage statusCode={404} />;
  }

  const showRequestButton = hasPermission(
    [Permission.REQUEST, Permission.REQUEST_TV],
    { type: 'or' }
  );

  const seasonCount = tv.seasons.filter((s) => s.seasonNumber !== 0).length;

  return (
    <div>
      <PageTitle title={tv.name} />
      <RequestModal
        show={showRequestModal}
        type="tv"
        tmdbId={tv.id}
        onCancel={() => setShowRequestModal(false)}
        onComplete={() => setShowRequestModal(false)}
      />
      {tv.backdropPath && (
        <div className="absolute left-0 right-0 top-0 -z-10 h-96">
          <div className="absolute inset-0">
            <CachedImage
              type="tmdb"
              alt=""
              src={`https://image.tmdb.org/t/p/w1920_and_h800_multi_faces${tv.backdropPath}`}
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
              tv.posterPath
                ? `https://image.tmdb.org/t/p/w600_and_h900_bestv2${tv.posterPath}`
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
            {tv.name}{' '}
            {tv.firstAirDate && (
              <span className="text-2xl text-gray-400">
                ({tv.firstAirDate.slice(0, 4)})
              </span>
            )}
          </h1>
          <div className="mt-1 mb-2 flex flex-wrap items-center justify-center gap-2 text-sm lg:justify-start">
            {tv.genres.map((g) => (
              <span key={g.id} className="rounded-full bg-gray-700 px-3 py-1">
                {g.name}
              </span>
            ))}
            {seasonCount > 0 && (
              <span>
                {intl.formatMessage(messages.seasons, { seasonCount })}
              </span>
            )}
          </div>
          <div className="mb-4 flex items-center justify-center gap-2 lg:justify-start">
            {tv.mediaInfo && tv.mediaInfo.status !== MediaStatus.UNKNOWN && (
              <StatusBadgeMini status={tv.mediaInfo.status} />
            )}
            {showRequestButton &&
              (!tv.mediaInfo || tv.mediaInfo.status === MediaStatus.UNKNOWN) && (
                <Button buttonType="primary" onClick={() => setShowRequestModal(true)}>
                  <ArrowDownTrayIcon />
                  <span>{intl.formatMessage(globalMessages.request)}</span>
                </Button>
              )}
          </div>
          <p className="max-w-3xl">
            {tv.overview || intl.formatMessage(messages.overviewunavailable)}
          </p>
        </div>
      </div>

      {tv.credits.cast.length > 0 && (
        <>
          <div className="slider-header">
            <div className="slider-title">
              <span>{intl.formatMessage(messages.cast)}</span>
            </div>
          </div>
          <Slider
            sliderKey="cast"
            isLoading={false}
            items={tv.credits.cast.slice(0, 20).map((person) => (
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
        sliderKey="tv-recommendations"
        title={intl.formatMessage(messages.recommendations)}
        url={`/api/v1/tv/${tv.id}/recommendations`}
        hideWhenEmpty
      />
      <MediaSlider
        sliderKey="tv-similar"
        title={intl.formatMessage(messages.similar)}
        url={`/api/v1/tv/${tv.id}/similar`}
        hideWhenEmpty
      />
    </div>
  );
};

export default TvDetails;
