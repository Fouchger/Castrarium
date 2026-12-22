import IndexersSearch from '@app/components/Indexers/Search';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const IndexersSearchPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <IndexersSearch />;
};

export default IndexersSearchPage;
