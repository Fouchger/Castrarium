// Trimmed from upstream: no ImageFader backdrop collage or ExternalLinkBlock
// (TMDB/IMDb external link row) — those are decorative, not functional gaps.
// Everything that makes this page a real destination (bio, birth details,
// movie/TV-type filter, Appearances and Crew grids linking back into the
// app) is kept.
import CachedImage from '@app/components/Common/CachedImage';
import ErrorPage from '@app/components/Common/ErrorPage';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import TitleCard from '@app/components/TitleCard';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { groupBy } from 'lodash';
import { useRouter } from 'next/router';
import { useMemo, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.PersonDetails', {
  birthdate: 'Born {birthdate}',
  lifespan: '{birthdate} \u2013 {deathdate}',
  alsoknownas: 'Also Known As: {names}',
  appearsin: 'Appearances',
  crewmember: 'Crew',
  ascharacter: 'as {character}',
});

interface PersonDetailsType {
  id: number;
  name: string;
  biography: string;
  birthday?: string;
  deathday?: string;
  placeOfBirth?: string;
  profilePath?: string;
  alsoKnownAs?: string[];
  knownForDepartment?: string;
}

interface CreditItem {
  id: number;
  mediaType: 'movie' | 'tv';
  title?: string;
  name?: string;
  releaseDate?: string;
  firstAirDate?: string;
  posterPath?: string;
  overview: string;
  voteAverage: number;
  character?: string;
  job?: string;
  mediaInfo?: { status?: number };
}

interface CombinedCredits {
  cast: CreditItem[];
  crew: CreditItem[];
}

type MediaTypeFilter = 'all' | 'movie' | 'tv';

const PersonDetails = () => {
  const intl = useIntl();
  const router = useRouter();
  const [currentMediaType, setCurrentMediaType] =
    useState<MediaTypeFilter>('all');

  const { data, error } = useSWR<PersonDetailsType>(
    router.query.personId ? `/api/v1/person/${router.query.personId}` : null
  );
  const { data: combinedCredits, error: errorCombinedCredits } =
    useSWR<CombinedCredits>(
      router.query.personId
        ? `/api/v1/person/${router.query.personId}/combined_credits`
        : null
    );

  const sortedCast = useMemo(() => {
    const filtered = (combinedCredits?.cast ?? []).filter(
      (media) =>
        currentMediaType === 'all' || media.mediaType === currentMediaType
    );
    const grouped = groupBy(filtered, 'id');
    return Object.values(grouped)
      .map((objs) => ({
        ...objs[0],
        character: objs.map((pos) => pos.character).join(', '),
      }))
      .sort((a, b) => b.voteAverage - a.voteAverage);
  }, [combinedCredits, currentMediaType]);

  const sortedCrew = useMemo(() => {
    const filtered = (combinedCredits?.crew ?? []).filter(
      (media) =>
        currentMediaType === 'all' || media.mediaType === currentMediaType
    );
    const grouped = groupBy(filtered, 'id');
    return Object.values(grouped)
      .map((objs) => ({
        ...objs[0],
        job: objs.map((pos) => pos.job).join(', '),
      }))
      .sort((a, b) => b.voteAverage - a.voteAverage);
  }, [combinedCredits, currentMediaType]);

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  if (!data) {
    return <ErrorPage statusCode={404} />;
  }

  const personAttributes: string[] = [];
  if (data.birthday) {
    const dateFormat = {
      year: 'numeric' as const,
      month: 'long' as const,
      day: 'numeric' as const,
      timeZone: 'UTC' as const,
    };
    if (data.deathday) {
      personAttributes.push(
        intl.formatMessage(messages.lifespan, {
          birthdate: intl.formatDate(data.birthday, dateFormat),
          deathdate: intl.formatDate(data.deathday, dateFormat),
        })
      );
    } else {
      personAttributes.push(
        intl.formatMessage(messages.birthdate, {
          birthdate: intl.formatDate(data.birthday, dateFormat),
        })
      );
    }
  }
  if (data.placeOfBirth) {
    personAttributes.push(data.placeOfBirth);
  }

  const mediaTypePicker = (
    <select
      value={currentMediaType}
      onChange={(e) =>
        setCurrentMediaType(e.target.value as MediaTypeFilter)
      }
      className="rounded-md border border-gray-600 bg-gray-800 px-3 py-1 text-sm text-gray-100"
    >
      <option value="all">{intl.formatMessage(globalMessages.all)}</option>
      <option value="movie">{intl.formatMessage(globalMessages.movies)}</option>
      <option value="tv">{intl.formatMessage(globalMessages.tvshows)}</option>
    </select>
  );

  const renderGrid = (
    label: string,
    items: (CreditItem & { character?: string; job?: string })[]
  ) =>
    items.length > 0 && (
      <>
        <div className="slider-header">
          <div className="slider-title">
            <span>{label}</span>
          </div>
        </div>
        <ul className="cards-vertical">
          {items.map((media, index) => (
            <li key={`credit-${media.id}-${index}`}>
              <TitleCard
                id={media.id}
                title={media.mediaType === 'movie' ? media.title ?? '' : media.name ?? ''}
                year={
                  media.mediaType === 'movie'
                    ? media.releaseDate
                    : media.firstAirDate
                }
                image={media.posterPath}
                summary={media.overview}
                mediaType={media.mediaType}
                status={media.mediaInfo?.status}
                canExpand
              />
              {(media.character || media.job) && (
                <div className="mt-2 w-full truncate text-center text-xs text-gray-300">
                  {media.character
                    ? intl.formatMessage(messages.ascharacter, {
                        character: media.character,
                      })
                    : media.job}
                </div>
              )}
            </li>
          ))}
        </ul>
      </>
    );

  const cast = renderGrid(intl.formatMessage(messages.appearsin), sortedCast);
  const crew = renderGrid(intl.formatMessage(messages.crewmember), sortedCrew);

  return (
    <>
      <PageTitle title={data.name} />
      <div className="mb-8 mt-4 flex flex-col items-center lg:flex-row lg:items-start">
        {data.profilePath && (
          <div className="relative mb-6 mr-0 h-36 w-36 flex-shrink-0 overflow-hidden rounded-full ring-1 ring-gray-700 lg:mb-0 lg:mr-6 lg:h-44 lg:w-44">
            <CachedImage
              type="tmdb"
              src={`https://image.tmdb.org/t/p/w600_and_h900_bestv2${data.profilePath}`}
              alt=""
              style={{ width: '100%', height: '100%', objectFit: 'cover' }}
              fill
            />
          </div>
        )}
        <div className="w-full text-center text-gray-300 lg:text-left">
          <div className="flex w-full flex-col items-center justify-center gap-3 lg:flex-row lg:items-center lg:justify-between">
            <h1 className="text-3xl text-white lg:text-4xl">{data.name}</h1>
            {mediaTypePicker}
          </div>
          <div className="mb-2 mt-1 space-y-1 text-xs text-white sm:text-sm lg:text-base">
            <div>{personAttributes.join(' | ')}</div>
            {(data.alsoKnownAs ?? []).length > 0 && (
              <div>
                {intl.formatMessage(messages.alsoknownas, {
                  names: (data.alsoKnownAs ?? []).join(', '),
                })}
              </div>
            )}
          </div>
          {data.biography && (
            <p className="pt-2 text-left text-sm lg:text-base">
              {data.biography}
            </p>
          )}
        </div>
      </div>
      {data.knownForDepartment === 'Acting' ? (
        <>
          {cast}
          {crew}
        </>
      ) : (
        <>
          {crew}
          {cast}
        </>
      )}
      {!combinedCredits && !errorCombinedCredits && <LoadingSpinner />}
    </>
  );
};

export default PersonDetails;
