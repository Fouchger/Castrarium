// Trimmed from upstream: no "Request Collection" batch-request flow or
// aggregate 4K status badge — those are a bigger feature (collection-wide
// requesting) than this page needs to be a real, linkable destination.
// Poster/backdrop, title, overview, the movie grid and collection-wide
// blocklist/unblocklist are kept.
import BlocklistModal from '@app/components/BlocklistModal';
import Button from '@app/components/Common/Button';
import CachedImage from '@app/components/Common/CachedImage';
import ErrorPage from '@app/components/Common/ErrorPage';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import Tooltip from '@app/components/Common/Tooltip';
import TitleCard from '@app/components/TitleCard';
import useToasts from '@app/hooks/useToasts';
import { Permission, useUser } from '@app/hooks/useUser';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { EyeIcon, EyeSlashIcon } from '@heroicons/react/24/outline';
import { MediaStatus } from '@server/constants/media';
import axios from 'axios';
import { useRouter } from 'next/router';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR, { mutate } from 'swr';

const messages = defineMessages('components.CollectionDetails', {
  overview: 'Overview',
  removefromblocklistpartialcount:
    '{removeLabel} ({count, plural, one {# movie} other {# movies}})',
});

interface CollectionPart {
  id: number;
  mediaType: 'movie';
  title: string;
  overview: string;
  releaseDate?: string;
  posterPath?: string;
  voteAverage: number;
  mediaInfo?: { status?: number };
}

interface CollectionDetailsType {
  id: number;
  name: string;
  overview: string;
  posterPath?: string;
  backdropPath?: string;
  parts: CollectionPart[];
}

const CollectionDetails = () => {
  const intl = useIntl();
  const router = useRouter();
  const { hasPermission } = useUser();
  const { addToast } = useToasts();
  const [showBlocklistModal, setShowBlocklistModal] = useState(false);
  const [isBlocklistUpdating, setIsBlocklistUpdating] = useState(false);
  const url = router.query.collectionId
    ? `/api/v1/collection/${router.query.collectionId}`
    : null;
  const { data, error } = useSWR<CollectionDetailsType>(url);

  const onClickBlocklistBtn = async (): Promise<void> => {
    if (!data) return;
    setIsBlocklistUpdating(true);
    try {
      await axios.post(`/api/v1/blocklist/collection/${data.id}`);
      addToast(
        <span>
          {intl.formatMessage(globalMessages.blocklistSuccess, {
            title: data.name,
            strong: (msg: React.ReactNode) => <strong>{msg}</strong>,
          })}
        </span>,
        { appearance: 'success', autoDismiss: true }
      );
      if (url) mutate(url);
    } catch {
      addToast(intl.formatMessage(globalMessages.blocklistError), {
        appearance: 'error',
        autoDismiss: true,
      });
    }
    setIsBlocklistUpdating(false);
    setShowBlocklistModal(false);
  };

  const onClickUnblocklistBtn = async (): Promise<void> => {
    if (!data) return;
    setIsBlocklistUpdating(true);
    try {
      await axios.delete(`/api/v1/blocklist/collection/${data.id}`);
      addToast(
        <span>
          {intl.formatMessage(globalMessages.removeFromBlocklistSuccess, {
            title: data.name,
            strong: (msg: React.ReactNode) => <strong>{msg}</strong>,
          })}
        </span>,
        { appearance: 'success', autoDismiss: true }
      );
      if (url) mutate(url);
    } catch {
      addToast(intl.formatMessage(globalMessages.blocklistError), {
        appearance: 'error',
        autoDismiss: true,
      });
    }
    setIsBlocklistUpdating(false);
  };

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  if (!data) {
    return <ErrorPage statusCode={404} />;
  }

  const blocklistedParts = data.parts.filter(
    (part) => part.mediaInfo?.status === MediaStatus.BLOCKLISTED
  );
  const isCollectionBlocklisted = blocklistedParts.length > 0;
  const blocklistVisibility = hasPermission(
    [Permission.MANAGE_BLOCKLIST],
    { type: 'or' }
  );

  return (
    <div>
      <PageTitle title={data.name} />
      <BlocklistModal
        tmdbId={data.id}
        type="collection"
        show={showBlocklistModal}
        onCancel={() => setShowBlocklistModal(false)}
        onComplete={onClickBlocklistBtn}
        isUpdating={isBlocklistUpdating}
      />
      {data.backdropPath && (
        <div className="absolute left-0 right-0 top-0 -z-10 h-96">
          <div className="absolute inset-0">
            <CachedImage
              type="tmdb"
              alt=""
              src={`https://image.tmdb.org/t/p/w1920_and_h800_multi_faces${data.backdropPath}`}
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
              data.posterPath
                ? `https://image.tmdb.org/t/p/w600_and_h900_bestv2${data.posterPath}`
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
          <h1 className="text-3xl text-white md:text-4xl">{data.name}</h1>
          {blocklistVisibility && (
            <div className="mt-4 flex justify-center lg:justify-start">
              {isCollectionBlocklisted ? (
                <Tooltip
                  content={intl.formatMessage(
                    globalMessages.removefromBlocklist
                  )}
                >
                  <Button
                    buttonType="danger"
                    onClick={onClickUnblocklistBtn}
                    disabled={isBlocklistUpdating}
                  >
                    <EyeIcon />
                    <span>
                      {blocklistedParts.length === data.parts.length
                        ? intl.formatMessage(globalMessages.removefromBlocklist)
                        : intl.formatMessage(
                            messages.removefromblocklistpartialcount,
                            {
                              removeLabel: intl.formatMessage(
                                globalMessages.removefromBlocklist
                              ),
                              count: blocklistedParts.length,
                            }
                          )}
                    </span>
                  </Button>
                </Tooltip>
              ) : (
                <Tooltip content={intl.formatMessage(globalMessages.addToBlocklist)}>
                  <Button
                    buttonType="danger"
                    onClick={() => setShowBlocklistModal(true)}
                    disabled={isBlocklistUpdating}
                  >
                    <EyeSlashIcon />
                    <span>{intl.formatMessage(globalMessages.addToBlocklist)}</span>
                  </Button>
                </Tooltip>
              )}
            </div>
          )}
        </div>
      </div>
      {data.overview && (
        <div className="mt-6">
          <h2 className="text-xl font-bold text-white">
            {intl.formatMessage(messages.overview)}
          </h2>
          <p className="mt-2 text-gray-300">{data.overview}</p>
        </div>
      )}
      <div className="slider-header mt-6">
        <div className="slider-title">
          <span>{intl.formatMessage(globalMessages.movies)}</span>
        </div>
      </div>
      <ul className="cards-vertical">
        {data.parts.map((part) => (
          <li key={`collection-movie-${part.id}`}>
            <TitleCard
              id={part.id}
              title={part.title}
              image={part.posterPath}
              summary={part.overview}
              year={part.releaseDate}
              mediaType="movie"
              status={part.mediaInfo?.status}
              canExpand
            />
          </li>
        ))}
      </ul>
    </div>
  );
};

export default CollectionDetails;
