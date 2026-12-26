import UserSettings from '@app/components/UserProfile/UserSettings';
import UserNotificationSettings from '@app/components/UserProfile/UserSettings/UserNotificationSettings';
import UserNotificationsWebPush from '@app/components/UserProfile/UserSettings/UserNotificationSettings/UserNotificationsWebPush';
import type { NextPage } from 'next';

const NotificationsPage: NextPage = () => {
  return (
    <UserSettings>
      <UserNotificationSettings>
        <UserNotificationsWebPush />
      </UserNotificationSettings>
    </UserSettings>
  );
};

export default NotificationsPage;
