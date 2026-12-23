// Trimmed from upstream's NotificationTypeSelector: no media-auto-requested
// type (no Plex-watchlist-sync feature), tracked separately. The
// Request Processing Failed and issue-* types are kept for schema/UI
// parity with upstream (same precedent as the inert Issues permissions in
// PermissionEdit) even though this rewrite has no Radarr/Sonarr
// integration or Issues feature — they simply never fire.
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
  issuecreated: 'Issue Reported',
  issuecreatedDescription: 'Send notifications when issues are reported.',
  userissuecreatedDescription: 'Get notified when other users report issues.',
  issuecomment: 'Issue Comment',
  issuecommentDescription:
    'Send notifications when issues receive new comments.',
  userissuecommentDescription:
    'Get notified when issues you reported receive new comments.',
  adminissuecommentDescription:
    'Get notified when other users comment on issues.',
  issueresolved: 'Issue Resolved',
  issueresolvedDescription: 'Send notifications when issues are resolved.',
  userissueresolvedDescription:
    'Get notified when issues you reported are resolved.',
  adminissueresolvedDescription:
    'Get notified when issues are resolved by other users.',
  issuereopened: 'Issue Reopened',
  issuereopenedDescription: 'Send notifications when issues are reopened.',
  userissuereopenedDescription:
    'Get notified when issues you reported are reopened.',
  adminissuereopenedDescription:
    'Get notified when issues are reopened by other users.',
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
    {
      id: 'issue-created',
      name: intl.formatMessage(messages.issuecreated),
      description: intl.formatMessage(
        user ? messages.userissuecreatedDescription : messages.issuecreatedDescription
      ),
      value: Notification.ISSUE_CREATED,
      hidden: !!user && !hasPermission(Permission.MANAGE_ISSUES),
    },
    {
      id: 'issue-comment',
      name: intl.formatMessage(messages.issuecomment),
      description: intl.formatMessage(
        user
          ? hasPermission(Permission.MANAGE_ISSUES)
            ? messages.adminissuecommentDescription
            : messages.userissuecommentDescription
          : messages.issuecommentDescription
      ),
      value: Notification.ISSUE_COMMENT,
      hidden:
        !!user &&
        !hasPermission([Permission.MANAGE_ISSUES, Permission.CREATE_ISSUES], {
          type: 'or',
        }),
    },
    {
      id: 'issue-resolved',
      name: intl.formatMessage(messages.issueresolved),
      description: intl.formatMessage(
        user
          ? hasPermission(Permission.MANAGE_ISSUES)
            ? messages.adminissueresolvedDescription
            : messages.userissueresolvedDescription
          : messages.issueresolvedDescription
      ),
      value: Notification.ISSUE_RESOLVED,
      hidden:
        !!user &&
        !hasPermission([Permission.MANAGE_ISSUES, Permission.CREATE_ISSUES], {
          type: 'or',
        }),
    },
    {
      id: 'issue-reopened',
      name: intl.formatMessage(messages.issuereopened),
      description: intl.formatMessage(
        user
          ? hasPermission(Permission.MANAGE_ISSUES)
            ? messages.adminissuereopenedDescription
            : messages.userissuereopenedDescription
          : messages.issuereopenedDescription
      ),
      value: Notification.ISSUE_REOPENED,
      hidden:
        !!user &&
        !hasPermission([Permission.MANAGE_ISSUES, Permission.CREATE_ISSUES], {
          type: 'or',
        }),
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
