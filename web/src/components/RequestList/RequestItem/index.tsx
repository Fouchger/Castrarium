// Trimmed from upstream's RequestItem: no retry/"Remove from Radarr/Sonarr"
// actions (that integration is out of scope, tracked separately in #54), no
// Edit Request modal (the full AdvancedRequester isn't ported), and no
// per-request profile/server name. Keeps the full-width backdrop layout,
// status badge, requested/modified-by attribution and the
// approve/decline/delete actions, matching upstream's look.
import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import CachedImage from '@app/components/Common/CachedImage';
import ConfirmButton from '@app/components/Common/ConfirmButton';
import globalMessages from '@app/i18n/globalMessages';
import { Permission, useUser } from '@app/hooks/useUser';
import StatusBadge from '@app/components/StatusBadge';
import defineMessages from '@app/utils/defineMessages';
import { CheckIcon, TrashIcon, XMarkIcon } from '@heroicons/react/24/solid';
import { MediaRequestStatus, MediaStatus } from '@server/constants/media';
import axios from 'axios';
import Link from 'next/link';
import { FormattedRelativeTime, useIntl } from 'react-intl';
import useSWR, { mutate } from 'swr';

const messages = defineMessages('components.RequestList.RequestItem', {
  seasons: '{seasonCount, plural, one {Season} other {Seasons}}',
  requested: 'Requested',
  modified: 'Modified',
  modifieduserdate: '{date} by {user}',
  deleterequest: 'Delete Request',
  cancelRequest: 'Cancel Request',
});

interface MediaDetails {
  title?: string;
  name?: string;
  releaseDate?: string;
  firstAirDate?: string;
  backdropPath?: string;
  posterPath?: string;
}

export interface RequestItemData {
  id: number;
  type: 'movie' | 'tv';
  status: number;
  is4k?: boolean;
  seasons?: number[];
  requestedBy: { id: number; displayName: string; avatar?: string };
  modifiedBy?: { id: number; displayName: string; avatar?: string };
  createdAt: string;
  updatedAt: string;
  media?: { tmdbId: number; status: MediaStatus; status4k?: MediaStatus };
}

interface RequestItemProps {
  request: RequestItemData;
  onDeleted?: () => void;
}

const RequestItem = ({ request, onDeleted }: RequestItemProps) => {
  const intl = useIntl();
  const { hasPermission, user } = useUser();
  const tmdbId = request.media?.tmdbId;
  const { data: title } = useSWR<MediaDetails>(
    tmdbId ? `/api/v1/${request.type}/${tmdbId}` : null
  );

  const canManage = hasPermission(Permission.MANAGE_REQUESTS);
  const isOwnRequest = request.requestedBy.id === user?.id;
  const canDelete =
    canManage || (isOwnRequest && request.status === MediaRequestStatus.PENDING);

  const refresh = () => {
    mutate(
      (key) => typeof key === 'string' && key.startsWith('/api/v1/request?')
    );
    mutate('/api/v1/request/count');
  };

  const modifyRequest = async (action: 'approve' | 'decline') => {
    await axios.post(`/api/v1/request/${request.id}/${action}`);
    refresh();
  };

  const deleteRequest = async () => {
    await axios.delete(`/api/v1/request/${request.id}`);
    refresh();
    onDeleted?.();
  };

  const mediaStatus = request.is4k
    ? request.media?.status4k
    : request.media?.status;

  const name = title?.title ?? title?.name;
  const year = (title?.releaseDate ?? title?.firstAirDate)?.slice(0, 4);

  return (
    <div className="relative flex w-full flex-col justify-between overflow-hidden rounded-xl bg-gray-800 py-2 text-gray-400 shadow-md ring-1 ring-gray-700 xl:h-28 xl:flex-row">
      {title?.backdropPath && (
        <div className="absolute inset-0 z-0 w-full bg-cover bg-center xl:w-2/3">
          <CachedImage
            type="tmdb"
            src={`https://image.tmdb.org/t/p/w1920_and_h800_multi_faces${title.backdropPath}`}
            alt=""
            fill
            style={{ objectFit: 'cover' }}
          />
          <div
            className="absolute inset-0"
            style={{
              backgroundImage:
                'linear-gradient(90deg, rgba(31, 41, 55, 0.47) 0%, rgba(31, 41, 55, 1) 100%)',
            }}
          />
        </div>
      )}
      <div className="relative flex w-full flex-col justify-between overflow-hidden sm:flex-row">
        <div className="relative z-10 flex w-full items-center overflow-hidden pl-4 pr-4 sm:pr-0 xl:w-7/12 2xl:w-2/3">
          <Link
            href={tmdbId ? `/${request.type}/${tmdbId}` : '#'}
            className="relative h-auto w-12 flex-shrink-0 scale-100 transform-gpu overflow-hidden rounded-md transition duration-300 hover:scale-105"
          >
            <div className="relative aspect-[2/3] w-full bg-gray-700">
              {title?.posterPath && (
                <CachedImage
                  type="tmdb"
                  src={`https://image.tmdb.org/t/p/w600_and_h900_bestv2${title.posterPath}`}
                  alt=""
                  fill
                  style={{ objectFit: 'cover' }}
                />
              )}
            </div>
          </Link>
          <div className="flex flex-col justify-center overflow-hidden pl-2 xl:pl-4">
            {year && (
              <div className="pt-0.5 text-xs font-medium text-white sm:pt-1">
                {year}
              </div>
            )}
            <Link
              href={tmdbId ? `/${request.type}/${tmdbId}` : '#'}
              className="mr-2 min-w-0 truncate text-lg font-bold text-white hover:underline xl:text-xl"
            >
              {name ?? '...'}
            </Link>
            {request.type === 'tv' && (request.seasons?.length ?? 0) > 0 && (
              <div className="card-field">
                <span className="card-field-name">
                  {intl.formatMessage(messages.seasons, {
                    seasonCount: request.seasons?.length ?? 0,
                  })}
                </span>
                <div className="hide-scrollbar flex flex-nowrap overflow-x-scroll">
                  {request.seasons?.map((season) => (
                    <span key={`season-${season}`} className="mr-2">
                      <Badge>{season}</Badge>
                    </span>
                  ))}
                </div>
              </div>
            )}
          </div>
        </div>
        <div className="z-10 ml-4 mt-4 flex w-full flex-col justify-center gap-1 overflow-hidden pr-4 text-sm sm:ml-2 sm:mt-0 xl:flex-1 xl:pr-0">
          <div className="card-field">
            <span className="card-field-name">
              {intl.formatMessage(globalMessages.status)}
            </span>
            {request.status === MediaRequestStatus.DECLINED ? (
              <Badge badgeType="danger">
                {intl.formatMessage(globalMessages.declined)}
              </Badge>
            ) : request.status === MediaRequestStatus.FAILED ? (
              <Badge badgeType="danger">
                {intl.formatMessage(globalMessages.failed)}
              </Badge>
            ) : (
              <StatusBadge status={mediaStatus} is4k={request.is4k} />
            )}
          </div>
          <div className="card-field">
            <span className="card-field-name">
              {intl.formatMessage(messages.requested)}
            </span>
            <span className="flex truncate text-sm text-gray-300">
              {intl.formatMessage(messages.modifieduserdate, {
                date: (
                  <FormattedRelativeTime
                    value={Math.floor(
                      (new Date(request.createdAt).getTime() - Date.now()) /
                        1000
                    )}
                    updateIntervalInSeconds={1}
                    numeric="auto"
                  />
                ),
                user: (
                  <span className="group flex items-center truncate">
                    <span className="avatar-sm ml-1.5">
                      <CachedImage
                        type="avatar"
                        src={request.requestedBy.avatar ?? ''}
                        alt=""
                        className="avatar-sm object-cover"
                        width={20}
                        height={20}
                      />
                    </span>
                    <span className="truncate text-sm">
                      {request.requestedBy.displayName}
                    </span>
                  </span>
                ),
              })}
            </span>
          </div>
          {request.modifiedBy && (
            <div className="card-field">
              <span className="card-field-name">
                {intl.formatMessage(messages.modified)}
              </span>
              <span className="flex truncate text-sm text-gray-300">
                {intl.formatMessage(messages.modifieduserdate, {
                  date: (
                    <FormattedRelativeTime
                      value={Math.floor(
                        (new Date(request.updatedAt).getTime() - Date.now()) /
                          1000
                      )}
                      updateIntervalInSeconds={1}
                      numeric="auto"
                    />
                  ),
                  user: (
                    <span className="group flex items-center truncate">
                      <span className="avatar-sm ml-1.5">
                        <CachedImage
                          type="avatar"
                          src={request.modifiedBy.avatar ?? ''}
                          alt=""
                          className="avatar-sm object-cover"
                          width={20}
                          height={20}
                        />
                      </span>
                      <span className="truncate text-sm">
                        {request.modifiedBy.displayName}
                      </span>
                    </span>
                  ),
                })}
              </span>
            </div>
          )}
        </div>
      </div>
      <div className="z-10 mt-4 flex w-full flex-col justify-center space-y-2 pl-4 pr-4 xl:mt-0 xl:w-96 xl:items-end xl:pl-0">
        {request.status === MediaRequestStatus.PENDING && canManage && (
          <div className="flex w-full flex-row space-x-2">
            <Button
              className="w-full"
              buttonType="success"
              onClick={() => modifyRequest('approve')}
            >
              <CheckIcon />
              <span>{intl.formatMessage(globalMessages.approve)}</span>
            </Button>
            <Button
              className="w-full"
              buttonType="danger"
              onClick={() => modifyRequest('decline')}
            >
              <XMarkIcon />
              <span>{intl.formatMessage(globalMessages.decline)}</span>
            </Button>
          </div>
        )}
        {request.status === MediaRequestStatus.PENDING && !canManage && isOwnRequest && (
          <ConfirmButton
            onClick={deleteRequest}
            confirmText={intl.formatMessage(globalMessages.areyousure)}
            className="w-full"
          >
            <XMarkIcon />
            <span>{intl.formatMessage(messages.cancelRequest)}</span>
          </ConfirmButton>
        )}
        {request.status !== MediaRequestStatus.PENDING && canDelete && (
          <ConfirmButton
            onClick={deleteRequest}
            confirmText={intl.formatMessage(globalMessages.areyousure)}
            className="w-full"
          >
            <TrashIcon />
            <span>{intl.formatMessage(messages.deleterequest)}</span>
          </ConfirmButton>
        )}
      </div>
    </div>
  );
};

export default RequestItem;
