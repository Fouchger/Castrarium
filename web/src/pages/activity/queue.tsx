import Queue from '@app/components/MovieActivity/Queue';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const QueuePage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <Queue />;
};

export default QueuePage;
