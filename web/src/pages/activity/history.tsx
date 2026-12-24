import History from '@app/components/MovieActivity/History';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const HistoryPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <History />;
};

export default HistoryPage;
