import IndexersHistory from '@app/components/Indexers/History';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const IndexersHistoryPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <IndexersHistory />;
};

export default IndexersHistoryPage;
