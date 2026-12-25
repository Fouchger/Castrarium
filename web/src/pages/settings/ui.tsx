import SettingsLayout from '@app/components/Settings/SettingsLayout';
import SettingsUI from '@app/components/Settings/SettingsUI';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const UISettingsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return (
    <SettingsLayout>
      <SettingsUI />
    </SettingsLayout>
  );
};

export default UISettingsPage;
