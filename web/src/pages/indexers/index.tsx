import Indexers from '@app/components/Indexers';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const IndexersPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <Indexers />;
};

export default IndexersPage;
