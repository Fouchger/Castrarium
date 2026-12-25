import EpisodeWanted from '@app/components/EpisodeWanted';
import type { NextPage } from 'next';

const WantedEpisodesCutoffUnmetPage: NextPage = () => {
  return <EpisodeWanted variant="cutoffUnmet" />;
};

export default WantedEpisodesCutoffUnmetPage;
