import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import defineMessages from '@app/utils/defineMessages';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

// Sonarr's own Wanted > Missing / Cutoff Unmet tables, at episode
// granularity (see issue #251) -- unlike MovieWanted, this has no
// Search/Grab actions yet, since automatic search+grab for series
// (issue #252) depends on #246's movie automation pattern landing here
// first.
const messages = defineMessages('components.EpisodeWanted', {
  missing: 'Missing',
  cutoffunmet: 'Cutoff Unmet',
  empty: 'Nothing here.',
  series: 'Series',
  episode: 'Episode',
  title: 'Title',
  airdate: 'Air Date',
  quality: 'Quality',
});

interface EpisodeEntry {
  id: number;
  seasonNumber: number;
  episodeNumber: number;
  title: string;
  airDate?: string;
  fileQuality?: string;
  seriesId: number;
  seriesTitle: string;
}

interface EpisodeWantedProps {
  variant: 'missing' | 'cutoffUnmet';
}

const episodeCode = (e: EpisodeEntry) =>
  `S${String(e.seasonNumber).padStart(2, '0')}E${String(e.episodeNumber).padStart(2, '0')}`;

const EpisodeWanted = ({ variant }: EpisodeWantedProps) => {
  const intl = useIntl();
  const endpoint =
    variant === 'missing'
      ? '/api/v1/wanted/episodes/missing'
      : '/api/v1/wanted/episodes/cutoffunmet';
  const { data: episodes } = useSWR<EpisodeEntry[]>(endpoint);

  const title = intl.formatMessage(
    variant === 'missing' ? messages.missing : messages.cutoffunmet
  );

  return (
    <>
      <PageTitle title={title} />
      <Header>{title}</Header>
      <div className="mt-4">
        {!episodes ? (
          <LoadingSpinner />
        ) : episodes.length === 0 ? (
          <p className="text-gray-400">{intl.formatMessage(messages.empty)}</p>
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-gray-700 text-left text-sm text-gray-400">
                <th className="py-2">{intl.formatMessage(messages.series)}</th>
                <th className="py-2">{intl.formatMessage(messages.episode)}</th>
                <th className="py-2">{intl.formatMessage(messages.title)}</th>
                <th className="py-2">{intl.formatMessage(messages.airdate)}</th>
                {variant === 'cutoffUnmet' && (
                  <th className="py-2">{intl.formatMessage(messages.quality)}</th>
                )}
              </tr>
            </thead>
            <tbody>
              {episodes.map((e) => (
                <tr key={e.id} className="border-b border-gray-800">
                  <td className="py-2">{e.seriesTitle}</td>
                  <td className="py-2">{episodeCode(e)}</td>
                  <td className="py-2">{e.title}</td>
                  <td className="py-2">{e.airDate}</td>
                  {variant === 'cutoffUnmet' && <td className="py-2">{e.fileQuality}</td>}
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </>
  );
};

export default EpisodeWanted;
