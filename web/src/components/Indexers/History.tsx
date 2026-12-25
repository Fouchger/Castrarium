import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Table from '@app/components/Common/Table';
import IndexersLayout from '@app/components/Indexers/IndexersLayout';
import { useUpdateQueryParams } from '@app/hooks/useUpdateQueryParams';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ChevronLeftIcon, ChevronRightIcon } from '@heroicons/react/24/solid';
import { useRouter } from 'next/router';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Indexers.History', {
  indexer: 'Indexer',
  query: 'Query',
  event: 'Event',
  status: 'Status',
  elapsed: 'Elapsed',
  date: 'Date',
  success: 'Success',
  failed: 'Failed',
  noHistory: 'No indexer activity recorded yet.',
  eventTest: 'Test',
  eventSearch: 'Search',
});

interface IndexerHistoryEntry {
  id: number;
  indexerId: number;
  indexerName: string;
  eventType: string;
  query?: string;
  success: boolean;
  errorMessage?: string;
  elapsedMs: number;
  createdAt: string;
}

interface IndexerHistoryResponse {
  pageInfo: { page: number; pages: number; results: number };
  results: IndexerHistoryEntry[];
}

const eventLabel = (
  eventType: string,
  intl: ReturnType<typeof useIntl>
) => {
  switch (eventType) {
    case 'indexerQuery':
      return intl.formatMessage(messages.eventTest);
    case 'releaseGrabbed':
      return intl.formatMessage(messages.eventSearch);
    default:
      return eventType;
  }
};

const PAGE_SIZE = 25;

const IndexersHistory = () => {
  const intl = useIntl();
  const router = useRouter();
  const page = router.query.page ? Number(router.query.page) : 1;
  const pageIndex = page - 1;
  const updateQueryParams = useUpdateQueryParams({ page: page.toString() });

  const { data, error } = useSWR<IndexerHistoryResponse>(
    `/api/v1/indexer/history?take=${PAGE_SIZE}&skip=${pageIndex * PAGE_SIZE}`,
    { keepPreviousData: true }
  );

  if (!data && !error) {
    return (
      <IndexersLayout>
        <LoadingSpinner />
      </IndexersLayout>
    );
  }

  const entries = data?.results ?? [];
  const hasNextPage = (data?.pageInfo.pages ?? 0) > pageIndex + 1;
  const hasPrevPage = pageIndex > 0;

  return (
    <IndexersLayout>
      {entries.length === 0 ? (
        <p className="text-gray-600 dark:text-gray-400">
          {intl.formatMessage(messages.noHistory)}
        </p>
      ) : (
        <Table>
          <thead>
            <tr>
              <Table.TH>{intl.formatMessage(messages.indexer)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.event)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.query)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.status)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.elapsed)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.date)}</Table.TH>
            </tr>
          </thead>
          <Table.TBody>
            {entries.map((entry) => (
              <tr key={`history-${entry.id}`}>
                <Table.TD>{entry.indexerName}</Table.TD>
                <Table.TD>{eventLabel(entry.eventType, intl)}</Table.TD>
                <Table.TD>{entry.query || '-'}</Table.TD>
                <Table.TD>
                  <Badge badgeType={entry.success ? 'success' : 'danger'}>
                    {intl.formatMessage(entry.success ? messages.success : messages.failed)}
                  </Badge>
                  {!entry.success && entry.errorMessage && (
                    <div className="mt-1 text-xs text-gray-600 dark:text-gray-400">
                      {entry.errorMessage}
                    </div>
                  )}
                </Table.TD>
                <Table.TD>{entry.elapsedMs}ms</Table.TD>
                <Table.TD>
                  {intl.formatDate(entry.createdAt, {
                    year: 'numeric',
                    month: 'short',
                    day: 'numeric',
                    hour: 'numeric',
                    minute: 'numeric',
                  })}
                </Table.TD>
              </tr>
            ))}
            <tr className="bg-gray-100 dark:bg-gray-700">
              <Table.TD colSpan={6} noPadding>
                <nav
                  className="flex w-full items-center justify-end space-x-2 px-6 py-3"
                  aria-label="Pagination"
                >
                  <Button
                    disabled={!hasPrevPage}
                    onClick={() => updateQueryParams('page', (page - 1).toString())}
                  >
                    <ChevronLeftIcon />
                    <span>{intl.formatMessage(globalMessages.previous)}</span>
                  </Button>
                  <Button
                    disabled={!hasNextPage}
                    onClick={() => updateQueryParams('page', (page + 1).toString())}
                  >
                    <span>{intl.formatMessage(globalMessages.next)}</span>
                    <ChevronRightIcon />
                  </Button>
                </nav>
              </Table.TD>
            </tr>
          </Table.TBody>
        </Table>
      )}
    </IndexersLayout>
  );
};

export default IndexersHistory;
