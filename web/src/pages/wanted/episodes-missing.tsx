import EpisodeWanted from '@app/components/EpisodeWanted';
import type { NextPage } from 'next';

const WantedEpisodesMissingPage: NextPage = () => {
  return <EpisodeWanted variant="missing" />;
};

export default WantedEpisodesMissingPage;
