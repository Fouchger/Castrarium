// Trimmed from upstream: movie/tv results only (no collection/person cards,
// no Plex watchlist items, no blocklist-visibility permission check — those
// depend on subsystems this rewrite doesn't have yet).
import TitleCard from '@app/components/TitleCard';
import globalMessages from '@app/i18n/globalMessages';
import useVerticalScroll from '@app/hooks/useVerticalScroll';
import type { MovieResult, TvResult } from '@server/models/Search';
import { useIntl } from 'react-intl';

type ListViewProps = {
  items?: (TvResult | MovieResult)[];
  isEmpty?: boolean;
  isLoading?: boolean;
  isReachingEnd?: boolean;
  onScrollBottom: () => void;
};

const ListView = ({
  items,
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
        <div className="mt-64 w-full text-center text-2xl text-gray-400">
          {intl.formatMessage(globalMessages.noresults)}
        </div>
      )}
      <ul className="cards-vertical">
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
