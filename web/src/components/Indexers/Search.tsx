import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Table from '@app/components/Common/Table';
import IndexersLayout from '@app/components/Indexers/IndexersLayout';
import defineMessages from '@app/utils/defineMessages';
import { MagnifyingGlassIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Indexers.Search', {
  query: 'Search',
  searchPlaceholder: 'Search query…',
  categories: 'Categories',
  categoriesPlaceholder: 'Category IDs, comma-separated',
  searchButton: 'Search',
  searching: 'Searching…',
  indexer: 'Indexer',
  title: 'Title',
  size: 'Size',
  published: 'Published',
  noResults: 'No results for this search yet.',
  searchFailed: 'One or more indexers failed to respond; showing the rest.',
});

interface IndexerRelease {
  title: string;
  downloadUrl: string;
  size: number;
  publishDate: string;
}

interface IndexerSearchResult {
  indexerId: number;
  indexerName: string;
  releases?: IndexerRelease[];
  error?: string;
}

const formatSize = (bytes: number) => {
  if (!bytes) {
    return '-';
  }
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${value.toFixed(1)} ${units[unit]}`;
};

const IndexersSearch = () => {
  const intl = useIntl();
  const [query, setQuery] = useState('');
  const [categories, setCategories] = useState('');
  const [loading, setLoading] = useState(false);
  const [results, setResults] = useState<IndexerSearchResult[] | null>(null);

  const search = async () => {
    setLoading(true);
    try {
      const { data } = await axios.get<IndexerSearchResult[]>('/api/v1/indexer/search', {
        params: { query, categories },
      });
      setResults(data);
    } finally {
      setLoading(false);
    }
  };

  const releases = (results ?? []).flatMap((r) =>
    (r.releases ?? []).map((release) => ({ ...release, indexerName: r.indexerName }))
  );
  const hasErrors = (results ?? []).some((r) => r.error);

  return (
    <IndexersLayout>
      <div className="mb-4 flex flex-col gap-2 sm:flex-row">
        <div className="flex flex-grow items-center">
          <span className="inline-flex cursor-default items-center rounded-l-md border border-r-0 border-gray-300 bg-gray-200 px-3 text-sm text-gray-700 dark:border-gray-500 dark:bg-gray-800 dark:text-gray-100">
            <MagnifyingGlassIcon className="h-6 w-6" />
          </span>
          <input
            type="text"
            className="rounded-none min-w-48 flex-grow"
            placeholder={intl.formatMessage(messages.searchPlaceholder)}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && search()}
            aria-label={intl.formatMessage(messages.query)}
          />
          <input
            type="text"
            className="rounded-r-only w-48"
            placeholder={intl.formatMessage(messages.categoriesPlaceholder)}
            value={categories}
            onChange={(e) => setCategories(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && search()}
            aria-label={intl.formatMessage(messages.categories)}
          />
        </div>
        <Button buttonType="primary" disabled={loading} onClick={() => search()}>
          {loading
            ? intl.formatMessage(messages.searching)
            : intl.formatMessage(messages.searchButton)}
        </Button>
      </div>

      {loading && <LoadingSpinner />}

      {!loading && hasErrors && (
        <div className="mb-4 text-sm text-yellow-700 dark:text-yellow-400">
          {intl.formatMessage(messages.searchFailed)}
        </div>
      )}

      {!loading && results && releases.length === 0 && (
        <p className="text-gray-600 dark:text-gray-400">
          {intl.formatMessage(messages.noResults)}
        </p>
      )}

      {!loading && releases.length > 0 && (
        <Table>
          <thead>
            <tr>
              <Table.TH>{intl.formatMessage(messages.indexer)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.title)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.size)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.published)}</Table.TH>
            </tr>
          </thead>
          <Table.TBody>
            {releases.map((release, index) => (
              <tr key={`release-${index}`}>
                <Table.TD>
                  <Badge>{release.indexerName}</Badge>
                </Table.TD>
                <Table.TD>
                  <a
                    href={release.downloadUrl}
                    target="_blank"
                    rel="noreferrer"
                    className="hover:underline"
                  >
                    {release.title}
                  </a>
                </Table.TD>
                <Table.TD>{formatSize(release.size)}</Table.TD>
                <Table.TD>
                  {release.publishDate
                    ? intl.formatDate(release.publishDate, {
                        year: 'numeric',
                        month: 'short',
                        day: 'numeric',
                      })
                    : '-'}
                </Table.TD>
              </tr>
            ))}
          </Table.TBody>
        </Table>
      )}
    </IndexersLayout>
  );
};

export default IndexersSearch;
