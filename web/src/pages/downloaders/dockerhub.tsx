import SettingsDockerHub from '@app/components/Settings/SettingsDockerHub';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const DockerHubSettingsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <SettingsDockerHub />;
};

export default DockerHubSettingsPage;
