import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import defineMessages from '@app/utils/defineMessages';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

// Reads live from qbittorrent — there's no separate DB-tracked queue, same
// as Radarr's own Activity > Queue reading straight from its download
// client (see internal/httpapi.handleListQueue).
const messages = defineMessages('components.MovieActivity.Queue', {
  queue: 'Queue',
  empty: 'Nothing is downloading right now.',
  name: 'Movie',
  size: 'Size',
  progress: 'Progress',
  state: 'State',
});

interface Torrent {
  hash: string;
  name: string;
  category: string;
  size: number;
  progress: number;
  state: string;
  eta: number;
}

const formatSize = (bytes: number) => {
  if (!bytes) return '';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  return `${value.toFixed(1)} ${units[unit]}`;
};

const Queue = () => {
  const intl = useIntl();
  const { data: torrents } = useSWR<Torrent[]>('/api/v1/queue', {
    refreshInterval: 5000,
  });
  const title = intl.formatMessage(messages.queue);

  return (
    <>
      <PageTitle title={title} />
      <Header>{title}</Header>
      <div className="mt-4">
        {!torrents ? (
          <LoadingSpinner />
        ) : torrents.length === 0 ? (
          <p className="text-gray-600 dark:text-gray-400">{intl.formatMessage(messages.empty)}</p>
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-gray-300 text-left text-sm text-gray-600 dark:border-gray-700 dark:text-gray-400">
                <th className="py-2">{intl.formatMessage(messages.name)}</th>
                <th className="py-2">{intl.formatMessage(messages.size)}</th>
                <th className="py-2">{intl.formatMessage(messages.progress)}</th>
                <th className="py-2">{intl.formatMessage(messages.state)}</th>
              </tr>
            </thead>
            <tbody>
              {torrents.map((t) => (
                <tr key={t.hash} className="border-b border-gray-200 dark:border-gray-800">
                  <td className="py-2">{t.name}</td>
                  <td className="py-2">{formatSize(t.size)}</td>
                  <td className="py-2">
                    <div className="h-2 w-32 overflow-hidden rounded bg-gray-300 dark:bg-gray-700">
                      <div
                        className="h-full bg-indigo-500"
                        style={{ width: `${Math.round(t.progress * 100)}%` }}
                      />
                    </div>
                  </td>
                  <td className="py-2">{t.state}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </>
  );
};

export default Queue;
