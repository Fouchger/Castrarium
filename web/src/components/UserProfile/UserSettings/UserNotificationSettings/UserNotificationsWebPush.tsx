import defineMessages from '@app/utils/defineMessages';
import { useIntl } from 'react-intl';

const messages = defineMessages(
  'components.UserProfile.UserSettings.UserNotificationSettings',
  {
    webpushunavailable:
      'Web push notifications are not available in this version.',
  }
);

// Upstream manages this device's push subscription here. This rewrite has no
// push service (see internal/notifications), so the page says so.
const UserWebPushSettings = () => {
  const intl = useIntl();
  return (
    <p className="section text-gray-600 dark:text-gray-400">
      {intl.formatMessage(messages.webpushunavailable)}
    </p>
  );
};

export default UserWebPushSettings;
