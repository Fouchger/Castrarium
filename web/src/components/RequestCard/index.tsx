// Substantially trimmed from upstream's RequestCard (which also surfaces
// Radarr/Sonarr download progress and lets a requester edit their own
// request). This version shows the poster, title, requester and status, and
// — for users with MANAGE_REQUESTS — Approve/Decline buttons, which is the
// functional core of "recent requests."
import Button from '@app/components/Common/Button';
import CachedImage from '@app/components/Common/CachedImage';
import ConfirmButton from '@app/components/Common/ConfirmButton';
import StatusBadgeMini from '@app/components/Common/StatusBadgeMini';
import globalMessages from '@app/i18n/globalMessages';
import { Permission, useUser } from '@app/hooks/useUser';
import { withProperties } from '@app/utils/typeHelpers';
import { CheckIcon, TrashIcon, XMarkIcon } from '@heroicons/react/24/solid';
import { MediaStatus } from '@server/constants/media';
import axios from 'axios';
import Link from 'next/link';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR, { mutate } from 'swr';

interface MediaDetails {
  title?: string;
  name?: string;
  posterPath?: string;
}

interface RequestCardProps {
  request: {
    id: number;
    type: 'movie' | 'tv';
    status: number;
    requestedBy: { id: number; displayName: string };
    media?: { tmdbId: number; status: MediaStatus };
  };
  onDeleted?: () => void;
}

const RequestCard = ({ request, onDeleted }: RequestCardProps) => {
  const intl = useIntl();
  const { hasPermission, user } = useUser();
  const [isUpdating, setIsUpdating] = useState(false);
  const tmdbId = request.media?.tmdbId;
  const { data } = useSWR<MediaDetails>(
    tmdbId ? `/api/v1/${request.type}/${tmdbId}` : null
  );

  const canManage = hasPermission(Permission.MANAGE_REQUESTS);
  const canDelete =
    canManage || (request.requestedBy.id === user?.id && request.status === 1);

  const updateStatus = async (action: 'approve' | 'decline') => {
    setIsUpdating(true);
    try {
      await axios.post(`/api/v1/request/${request.id}/${action}`);
      mutate('/api/v1/request?filter=all&take=10&sort=added&skip=0');
    } finally {
      setIsUpdating(false);
    }
  };

  const deleteRequest = async () => {
    setIsUpdating(true);
    try {
      await axios.delete(`/api/v1/request/${request.id}`);
      mutate('/api/v1/request?filter=all&take=10&sort=added&skip=0');
      onDeleted?.();
    } finally {
      setIsUpdating(false);
    }
  };

  const title = data?.title ?? data?.name;

  return (
    <div className="w-72 overflow-hidden rounded-xl bg-white shadow ring-1 ring-gray-200 dark:bg-gray-800 dark:ring-gray-700">
      <Link
        href={tmdbId ? `/${request.type}/${tmdbId}` : '#'}
        className="flex items-center space-x-3 p-3"
      >
        <div className="relative h-20 w-14 flex-shrink-0 overflow-hidden rounded-md bg-gray-200 dark:bg-gray-700">
          {data?.posterPath && (
            <CachedImage
              type="tmdb"
              src={`https://image.tmdb.org/t/p/w300_and_h450_face${data.posterPath}`}
              alt=""
              fill
              style={{ objectFit: 'cover' }}
            />
          )}
        </div>
        <div className="min-w-0 flex-1">
          <div className="truncate font-bold text-gray-900 dark:text-white">
            {title ?? '...'}
          </div>
          <div className="truncate text-xs text-gray-500 dark:text-gray-400">
            Requested by {request.requestedBy.displayName}
          </div>
          {request.media?.status && (
            <div className="mt-1">
              <StatusBadgeMini status={request.media.status} shrink />
            </div>
          )}
        </div>
      </Link>
      {(canManage || canDelete) && (
        <div className="flex space-x-2 border-t border-gray-200 p-2 dark:border-gray-700">
          {canManage && request.status === 1 && (
            <>
              <Button
                buttonType="success"
                buttonSize="sm"
                disabled={isUpdating}
                onClick={() => updateStatus('approve')}
                className="flex-1"
              >
                <CheckIcon />
              </Button>
              <Button
                buttonType="danger"
                buttonSize="sm"
                disabled={isUpdating}
                onClick={() => updateStatus('decline')}
                className="flex-1"
              >
                <XMarkIcon />
              </Button>
            </>
          )}
          {canDelete && (
            <ConfirmButton
              onClick={deleteRequest}
              confirmText={intl.formatMessage(
                isUpdating ? globalMessages.deleting : globalMessages.areyousure
              )}
              className={`flex-1 ${isUpdating ? 'pointer-events-none opacity-50' : ''}`}
            >
              <TrashIcon />
            </ConfirmButton>
          )}
        </div>
      )}
    </div>
  );
};

const RequestCardPlaceholder = () => (
  <div className="h-28 w-72 animate-pulse rounded-xl bg-gray-200 dark:bg-gray-700" />
);

export default withProperties(RequestCard, { Placeholder: RequestCardPlaceholder });
