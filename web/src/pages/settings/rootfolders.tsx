import SettingsRootFolders from '@app/components/Settings/SettingsRootFolders';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const RootFoldersSettingsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <SettingsRootFolders />;
};

export default RootFoldersSettingsPage;
