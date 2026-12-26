// For users without a Plex token, /api/v1/discover/watchlist falls back to
// their local watchlist_item table, so this slider works the same way for
// both Plex and local accounts.
import Slider from '@app/components/Slider';
import TmdbTitleCard from '@app/components/TitleCard/TmdbTitleCard';
import { sliderTitles } from '@app/components/Discover/constants';
import { useUser } from '@app/hooks/useUser';
import defineMessages from '@app/utils/defineMessages';
import { ArrowRightCircleIcon } from '@heroicons/react/24/outline';
import Link from 'next/link';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Discover.PlexWatchlistSlider', {
  loadfailed: 'Unable to load your watchlist.',
  emptywatchlist:
    'Media added to your <PlexWatchlistSupportLink>Plex Watchlist</PlexWatchlistSupportLink> will appear here.',
});

interface WatchlistItem {
  id: number;
  ratingKey?: string;
  title: string;
  mediaType: 'movie' | 'tv';
  tmdbId: number;
}

interface WatchlistResponse {
  page: number;
  totalPages: number;
  totalResults: number;
  results: WatchlistItem[];
}

const PlexWatchlistSlider = () => {
  const intl = useIntl();
  const { user } = useUser();

  const { data: watchlistItems, error: watchlistError } =
    useSWR<WatchlistResponse>('/api/v1/discover/watchlist', {
      revalidateOnMount: true,
    });

  if (
    watchlistItems &&
    watchlistItems.results.length === 0 &&
    !user?.settings?.watchlistSyncMovies &&
    !user?.settings?.watchlistSyncTv
  ) {
    return null;
  }

  return (
    <>
      <div className="slider-header">
        <Link href="/discover/watchlist" className="slider-title">
          <span>{intl.formatMessage(sliderTitles.plexwatchlist)}</span>
          <ArrowRightCircleIcon />
        </Link>
      </div>
      <Slider
        sliderKey="watchlist"
        isLoading={!watchlistItems && !watchlistError}
        isEmpty={
          !!watchlistError ||
          (!!watchlistItems && watchlistItems.results.length === 0)
        }
        emptyMessage={watchlistError ? intl.formatMessage(messages.loadfailed) : intl.formatMessage(messages.emptywatchlist, {
          PlexWatchlistSupportLink: (msg: React.ReactNode) => (
            <a
              href="https://support.plex.tv/articles/universal-watchlist/"
              className="text-gray-900 transition duration-300 hover:underline dark:text-white"
              target="_blank"
              rel="noreferrer"
            >
              {msg}
            </a>
          ),
        })}
        items={watchlistItems?.results.map((item) => (
          <TmdbTitleCard
            id={item.tmdbId}
            key={`watchlist-slider-item-${item.ratingKey ?? item.tmdbId}`}
            tmdbId={item.tmdbId}
            type={item.mediaType}
            isAddedToWatchlist
          />
        ))}
      />
    </>
  );
};

export default PlexWatchlistSlider;
