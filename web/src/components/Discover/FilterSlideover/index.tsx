// Trimmed from upstream's FilterSlideover: release-date range uses plain
// date inputs instead of the Datepicker library, genres are plain
// checkboxes instead of a react-select GenreSelector, and original
// language/keywords/watch-provider region+ids are plain text inputs
// instead of autocomplete Selector components — those need TMDB search
// endpoints (keyword search, watch-provider lists) this rewrite doesn't
// have yet. Studio/status/certification/runtime/vote-count filters are
// left out entirely for the same reason.
import Button from '@app/components/Common/Button';
import SlideOver from '@app/components/Common/SlideOver';
import type { FilterOptions } from '@app/components/Discover/constants';
import { countActiveFilters } from '@app/components/Discover/constants';
import {
  useBatchUpdateQueryParams,
  useUpdateQueryParams,
} from '@app/hooks/useUpdateQueryParams';
import defineMessages from '@app/utils/defineMessages';
import { XCircleIcon } from '@heroicons/react/24/outline';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Discover.FilterSlideover', {
  filters: 'Filters',
  activefilters: '{count, plural, one {# Active Filter} other {# Active Filters}}',
  releaseDate: 'Release Date',
  firstAirDate: 'First Air Date',
  from: 'From',
  to: 'To',
  genres: 'Genres',
  keywords: 'Keywords',
  originalLanguage: 'Original Language',
  streamingservices: 'Streaming Services',
  watchregion: 'Watch Region',
  watchproviders: 'Watch Provider IDs',
  clearfilters: 'Clear Active Filters',
});

interface Genre {
  id: number;
  name: string;
}

type FilterSlideoverProps = {
  show: boolean;
  onClose: () => void;
  type: 'movie' | 'tv';
  currentFilters: FilterOptions;
};

const FilterSlideover = ({ show, onClose, type, currentFilters }: FilterSlideoverProps) => {
  const intl = useIntl();
  const updateQueryParams = useUpdateQueryParams({});
  const batchUpdateQueryParams = useBatchUpdateQueryParams({});
  const { data: genres } = useSWR<Genre[]>(show ? `/api/v1/genres/${type}` : null);

  const dateGte = type === 'movie' ? 'primaryReleaseDateGte' : 'firstAirDateGte';
  const dateLte = type === 'movie' ? 'primaryReleaseDateLte' : 'firstAirDateLte';
  const activeGenres = currentFilters.genre?.split(',') ?? [];

  return (
    <SlideOver
      show={show}
      title={intl.formatMessage(messages.filters)}
      subText={intl.formatMessage(messages.activefilters, {
        count: countActiveFilters(currentFilters),
      })}
      onClose={() => onClose()}
    >
      <div className="flex flex-col space-y-4">
        <div>
          <div className="mb-2 text-lg font-semibold">
            {intl.formatMessage(type === 'movie' ? messages.releaseDate : messages.firstAirDate)}
          </div>
          <div className="flex space-x-2">
            <div className="flex flex-col">
              <label className="mb-2" htmlFor="fromdate">
                {intl.formatMessage(messages.from)}
              </label>
              <input
                id="fromdate"
                type="date"
                value={currentFilters[dateGte] ?? ''}
                onChange={(e) => updateQueryParams(dateGte, e.target.value || undefined)}
              />
            </div>
            <div className="flex flex-col">
              <label className="mb-2" htmlFor="todate">
                {intl.formatMessage(messages.to)}
              </label>
              <input
                id="todate"
                type="date"
                value={currentFilters[dateLte] ?? ''}
                onChange={(e) => updateQueryParams(dateLte, e.target.value || undefined)}
              />
            </div>
          </div>
        </div>
        <span className="text-lg font-semibold">{intl.formatMessage(messages.genres)}</span>
        <div className="flex flex-wrap gap-2">
          {genres?.map((genre) => {
            const active = activeGenres.includes(genre.id.toString());
            return (
              <button
                key={genre.id}
                type="button"
                className={`rounded-full px-3 py-1 text-sm ${
                  active ? 'bg-indigo-600 text-white' : 'bg-gray-700 text-gray-300'
                }`}
                onClick={() => {
                  const next = active
                    ? activeGenres.filter((g) => g !== genre.id.toString())
                    : [...activeGenres, genre.id.toString()];
                  updateQueryParams('genre', next.length ? next.join(',') : undefined);
                }}
              >
                {genre.name}
              </button>
            );
          })}
        </div>
        <span className="text-lg font-semibold">
          {intl.formatMessage(messages.originalLanguage)}
        </span>
        <input
          type="text"
          placeholder="en"
          maxLength={2}
          value={currentFilters.language ?? ''}
          onChange={(e) => updateQueryParams('language', e.target.value || undefined)}
        />
        <span className="text-lg font-semibold">{intl.formatMessage(messages.keywords)}</span>
        <input
          type="text"
          placeholder="TMDB keyword IDs, comma-separated"
          value={currentFilters.keywords ?? ''}
          onChange={(e) => updateQueryParams('keywords', e.target.value || undefined)}
        />
        <span className="text-lg font-semibold">
          {intl.formatMessage(messages.streamingservices)}
        </span>
        <div className="flex space-x-2">
          <input
            type="text"
            placeholder={intl.formatMessage(messages.watchregion)}
            maxLength={2}
            value={currentFilters.watchRegion ?? ''}
            onChange={(e) =>
              updateQueryParams('watchRegion', e.target.value || undefined)
            }
          />
          <input
            type="text"
            placeholder={intl.formatMessage(messages.watchproviders)}
            value={currentFilters.watchProviders ?? ''}
            onChange={(e) =>
              updateQueryParams('watchProviders', e.target.value || undefined)
            }
          />
        </div>
        <div className="pt-4">
          <Button
            className="w-full"
            disabled={countActiveFilters(currentFilters) === 0}
            onClick={() => {
              const cleared: Record<string, undefined> = {};
              Object.keys(currentFilters).forEach((k) => {
                cleared[k] = undefined;
              });
              batchUpdateQueryParams(cleared);
              onClose();
            }}
          >
            <XCircleIcon />
            <span>{intl.formatMessage(messages.clearfilters)}</span>
          </Button>
        </div>
      </div>
    </SlideOver>
  );
};

export default FilterSlideover;
