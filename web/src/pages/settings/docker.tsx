import SettingsDocker from '@app/components/Settings/SettingsDocker';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const DockerSettingsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <SettingsDocker />;
};

export default DockerSettingsPage;
