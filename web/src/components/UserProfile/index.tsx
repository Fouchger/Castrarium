// Trimmed from upstream's UserProfile: no watchlist slider (Plex-only, not
// ported), no recently-watched slider (Tautulli-based), and no backdrop
// image fader behind the header (our ported RequestCard doesn't surface
// title/backdrop data to its parent). The quota tiles are kept but always
// show Unlimited for movies/series, since this rewrite has no Radarr/Sonarr
// quota enforcement yet (tracked with #54) — only the (real) total-request
// count is backed by live data.
import ErrorPage from '@app/components/Common/ErrorPage';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import RequestCard from '@app/components/RequestCard';
import Slider from '@app/components/Slider';
import ProfileHeader from '@app/components/UserProfile/ProfileHeader';
import { Permission, useUser } from '@app/hooks/useUser';
import defineMessages from '@app/utils/defineMessages';
import { ArrowRightCircleIcon } from '@heroicons/react/24/outline';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.UserProfile', {
  recentrequests: 'Recent Requests',
  totalrequests: 'Total Requests',
  movierequests: 'Movie Requests',
  seriesrequest: 'Series Requests',
  unlimited: 'Unlimited',
});

interface UserRequestsResponse {
  results: Parameters<typeof RequestCard>[0]['request'][];
}

const UserProfile = () => {
  const intl = useIntl();
  const router = useRouter();
  const { user, error } = useUser({ id: Number(router.query.userId) });
  const { user: currentUser, hasPermission: currentHasPermission } = useUser();

  const { data: requests, error: requestError } = useSWR<UserRequestsResponse>(
    user &&
      (user.id === currentUser?.id ||
        currentHasPermission(
          [Permission.MANAGE_REQUESTS, Permission.REQUEST_VIEW],
          { type: 'or' }
        ))
      ? `/api/v1/user/${user?.id}/requests?take=10&skip=0`
      : null
  );

  if (!user && !error) {
    return <LoadingSpinner />;
  }

  if (!user) {
    return <ErrorPage statusCode={404} />;
  }

  return (
    <>
      <PageTitle title={user.displayName} />
      <ProfileHeader user={user} />
      <div className="mt-6 grid grid-cols-1 gap-4 sm:grid-cols-3">
        <div className="rounded-lg border border-gray-300 bg-gray-100 bg-opacity-50 p-4 text-center dark:border-gray-700 dark:bg-gray-800">
          <div className="text-sm text-gray-600 dark:text-gray-400">
            {intl.formatMessage(messages.totalrequests)}
          </div>
          <div className="text-2xl font-bold text-gray-900 dark:text-white">
            {user.requestCount}
          </div>
        </div>
        <div className="rounded-lg border border-gray-300 bg-gray-100 bg-opacity-50 p-4 text-center dark:border-gray-700 dark:bg-gray-800">
          <div className="text-sm text-gray-600 dark:text-gray-400">
            {intl.formatMessage(messages.movierequests)}
          </div>
          <div className="text-2xl font-bold text-gray-900 dark:text-white">
            {intl.formatMessage(messages.unlimited)}
          </div>
        </div>
        <div className="rounded-lg border border-gray-300 bg-gray-100 bg-opacity-50 p-4 text-center dark:border-gray-700 dark:bg-gray-800">
          <div className="text-sm text-gray-600 dark:text-gray-400">
            {intl.formatMessage(messages.seriesrequest)}
          </div>
          <div className="text-2xl font-bold text-gray-900 dark:text-white">
            {intl.formatMessage(messages.unlimited)}
          </div>
        </div>
      </div>
      {(user.id === currentUser?.id ||
        currentHasPermission(
          [Permission.MANAGE_REQUESTS, Permission.REQUEST_VIEW],
          { type: 'or' }
        )) &&
        (!requests || !!requests.results.length) &&
        !requestError && (
          <>
            <div className="slider-header">
              <Link
                href={
                  currentHasPermission(
                    [Permission.MANAGE_REQUESTS, Permission.REQUEST_VIEW],
                    { type: 'or' }
                  )
                    ? `/users/${user?.id}/requests?filter=all`
                    : '/requests'
                }
                className="slider-title"
              >
                <span>{intl.formatMessage(messages.recentrequests)}</span>
                <ArrowRightCircleIcon />
              </Link>
            </div>
            <Slider
              sliderKey="requests"
              isLoading={!requests}
              items={(requests?.results ?? []).map((request) => (
                <RequestCard
                  key={`request-slider-item-${request.id}`}
                  request={request}
                />
              ))}
              placeholder={<RequestCard.Placeholder />}
            />
          </>
        )}
    </>
  );
};

export default UserProfile;
