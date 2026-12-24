import SettingsExternalMounts from '@app/components/Settings/SettingsExternalMounts';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const ExternalFoldersSettingsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <SettingsExternalMounts />;
};

export default ExternalFoldersSettingsPage;
