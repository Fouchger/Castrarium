import MovieWanted from '@app/components/MovieWanted';
import type { NextPage } from 'next';

const WantedCutoffUnmetPage: NextPage = () => {
  return <MovieWanted variant="cutoffUnmet" />;
};

export default WantedCutoffUnmetPage;
