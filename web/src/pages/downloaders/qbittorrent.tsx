import SettingsQbittorrent from '@app/components/Settings/SettingsQbittorrent';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const QbittorrentSettingsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <SettingsQbittorrent />;
};

export default QbittorrentSettingsPage;
