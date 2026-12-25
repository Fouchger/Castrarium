// Trimmed from upstream: movie/tv results only (no collection/person cards,
// no blocklist-visibility permission check — those depend on subsystems
// this rewrite doesn't have yet). Plex watchlist items are supported via
// plexItems, rendered with TmdbTitleCard the same way the slider does.
import TitleCard from '@app/components/TitleCard';
import TmdbTitleCard from '@app/components/TitleCard/TmdbTitleCard';
import globalMessages from '@app/i18n/globalMessages';
import useVerticalScroll from '@app/hooks/useVerticalScroll';
import type { MovieResult, TvResult } from '@server/models/Search';
import { useIntl } from 'react-intl';

interface PlexWatchlistItem {
  id: number;
  ratingKey?: string;
  tmdbId: number;
  mediaType: 'movie' | 'tv';
}

type ListViewProps = {
  items?: (TvResult | MovieResult)[];
  plexItems?: PlexWatchlistItem[];
  isEmpty?: boolean;
  isLoading?: boolean;
  isReachingEnd?: boolean;
  onScrollBottom: () => void;
};

const ListView = ({
  items,
  plexItems,
  isEmpty,
  isLoading,
  onScrollBottom,
  isReachingEnd,
}: ListViewProps) => {
  const intl = useIntl();
  useVerticalScroll(onScrollBottom, !isLoading && !isEmpty && !isReachingEnd);

  return (
    <>
      {isEmpty && (
        <div className="mt-64 w-full text-center text-2xl text-gray-500 dark:text-gray-400">
          {intl.formatMessage(globalMessages.noresults)}
        </div>
      )}
      <ul className="cards-vertical">
        {plexItems?.map((item) => (
          <li key={`watchlist-item-${item.ratingKey ?? item.tmdbId}`}>
            <TmdbTitleCard
              id={item.tmdbId}
              tmdbId={item.tmdbId}
              type={item.mediaType}
              canExpand
              isAddedToWatchlist
            />
          </li>
        ))}
        {items?.map((title, index) => (
          <li key={`${title.id}-${index}`}>
            <TitleCard
              id={title.id}
              image={title.posterPath}
              status={title.mediaInfo?.status}
              summary={title.overview}
              title={title.mediaType === 'movie' ? title.title : title.name}
              year={
                title.mediaType === 'movie'
                  ? title.releaseDate
                  : title.firstAirDate
              }
              mediaType={title.mediaType}
              canExpand
            />
          </li>
        ))}
        {isLoading &&
          !isReachingEnd &&
          [...Array(20)].map((_item, i) => (
            <li key={`placeholder-${i}`}>
              <TitleCard.Placeholder canExpand />
            </li>
          ))}
      </ul>
    </>
  );
};

export default ListView;
