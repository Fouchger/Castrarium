// Trimmed from upstream's NotificationTypeSelector: no media-auto-requested
// type (no Plex-watchlist-sync feature) and no issue-* types (no
// Issues-tracking feature), both tracked separately. The admin-only
// Request Processing Failed type is kept for schema parity even though
// this rewrite has no Radarr/Sonarr integration to ever fail — it simply
// never fires.
import NotificationType from '@app/components/NotificationTypeSelector/NotificationType';
import type { User } from '@app/hooks/useUser';
import { Permission, useUser } from '@app/hooks/useUser';
import defineMessages from '@app/utils/defineMessages';
import { hasNotificationType, Notification } from '@server/lib/notifications';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.NotificationTypeSelector', {
  notificationTypes: 'Notification Types',
  mediarequested: 'Request Pending Approval',
  mediarequestedDescription:
    'Send notifications when users submit new media requests which require approval.',
  usermediarequestedDescription:
    'Get notified when other users submit new media requests which require approval.',
  mediaapproved: 'Request Approved',
  mediaapprovedDescription:
    'Send notifications when media requests are manually approved.',
  usermediaapprovedDescription:
    'Get notified when your media requests are approved.',
  mediaAutoApproved: 'Request Automatically Approved',
  mediaAutoApprovedDescription:
    'Send notifications when users submit new media requests which are automatically approved.',
  usermediaAutoApprovedDescription:
    'Get notified when other users submit new media requests which are automatically approved.',
  mediaavailable: 'Request Available',
  mediaavailableDescription:
    'Send notifications when media requests become available.',
  usermediaavailableDescription:
    'Get notified when your media requests become available.',
  mediafailed: 'Request Processing Failed',
  mediafailedDescription:
    'Send notifications when media requests fail to be added to Radarr or Sonarr.',
  usermediafailedDescription:
    'Get notified when media requests fail to be added to Radarr or Sonarr.',
  mediadeclined: 'Request Declined',
  mediadeclinedDescription:
    'Send notifications when media requests are declined.',
  usermediadeclinedDescription:
    'Get notified when your media requests are declined.',
});

export interface NotificationItem {
  id: string;
  name: string;
  description: string;
  value: Notification;
  hidden?: boolean;
}

export const ALL_NOTIFICATIONS = Object.values(Notification)
  .filter((v) => !isNaN(Number(v)))
  .reduce((a, v) => a + Number(v), 0);

interface NotificationTypeSelectorProps {
  user?: User;
  enabledTypes?: number;
  currentTypes: number;
  onUpdate: (newTypes: number) => void;
  error?: string;
}

const NotificationTypeSelector = ({
  user,
  enabledTypes = ALL_NOTIFICATIONS,
  currentTypes,
  onUpdate,
  error,
}: NotificationTypeSelectorProps) => {
  const intl = useIntl();
  const { hasPermission } = useUser({ id: user?.id });

  const types: NotificationItem[] = [
    {
      id: 'media-requested',
      name: intl.formatMessage(messages.mediarequested),
      description: intl.formatMessage(
        user
          ? messages.usermediarequestedDescription
          : messages.mediarequestedDescription
      ),
      value: Notification.MEDIA_PENDING,
      hidden: !!user && !hasPermission(Permission.MANAGE_REQUESTS),
    },
    {
      id: 'media-auto-approved',
      name: intl.formatMessage(messages.mediaAutoApproved),
      description: intl.formatMessage(
        user
          ? messages.usermediaAutoApprovedDescription
          : messages.mediaAutoApprovedDescription
      ),
      value: Notification.MEDIA_AUTO_APPROVED,
      hidden: !!user && !hasPermission(Permission.MANAGE_REQUESTS),
    },
    {
      id: 'media-approved',
      name: intl.formatMessage(messages.mediaapproved),
      description: intl.formatMessage(
        user
          ? messages.usermediaapprovedDescription
          : messages.mediaapprovedDescription
      ),
      value: Notification.MEDIA_APPROVED,
    },
    {
      id: 'media-declined',
      name: intl.formatMessage(messages.mediadeclined),
      description: intl.formatMessage(
        user
          ? messages.usermediadeclinedDescription
          : messages.mediadeclinedDescription
      ),
      value: Notification.MEDIA_DECLINED,
    },
    {
      id: 'media-available',
      name: intl.formatMessage(messages.mediaavailable),
      description: intl.formatMessage(
        user
          ? messages.usermediaavailableDescription
          : messages.mediaavailableDescription
      ),
      value: Notification.MEDIA_AVAILABLE,
    },
    {
      id: 'media-failed',
      name: intl.formatMessage(messages.mediafailed),
      description: intl.formatMessage(
        user ? messages.usermediafailedDescription : messages.mediafailedDescription
      ),
      value: Notification.MEDIA_FAILED,
      hidden: !!user && !hasPermission(Permission.MANAGE_REQUESTS),
    },
  ];

  const availableTypes = types.filter(
    (type) => !type.hidden && hasNotificationType(type.value, enabledTypes)
  );

  if (!availableTypes.length) {
    return null;
  }

  return (
    <div role="group" aria-labelledby="group-label" className="form-group">
      <div className="form-row">
        <span id="group-label" className="group-label">
          {intl.formatMessage(messages.notificationTypes)}
          {!user && <span className="label-required">*</span>}
        </span>
        <div className="form-input-area">
          <div className="max-w-lg">
            {availableTypes.map((type) => (
              <NotificationType
                key={`notification-type-${type.id}`}
                option={type}
                currentTypes={currentTypes}
                onUpdate={onUpdate}
              />
            ))}
          </div>
          {error && <div className="error">{error}</div>}
        </div>
      </div>
    </div>
  );
};

export default NotificationTypeSelector;
