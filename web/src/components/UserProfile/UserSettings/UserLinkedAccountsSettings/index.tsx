// Trimmed from upstream's UserLinkedAccountsSettings: read-only. This
// rewrite only supports Plex OAuth at login (no Jellyfin/Emby media servers,
// no post-hoc account-linking flow), so there is nothing to link or unlink
// here — just the existing Plex account, when the user has one.
import PlexLogo from '@app/assets/services/plex.svg';
import PageTitle from '@app/components/Common/PageTitle';
import { UserType, useUser } from '@app/hooks/useUser';
import useSettings from '@app/hooks/useSettings';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ServerType } from '@server/constants/server';
import { useRouter } from 'next/router';
import { useIntl } from 'react-intl';

const messages = defineMessages(
  'components.UserProfile.UserSettings.UserLinkedAccountsSettings',
  {
    linkedAccounts: 'Linked Accounts',
    linkedAccountsHint:
      'These external accounts are linked to your {applicationName} account.',
    noLinkedAccounts:
      'You do not have any external accounts linked to your account.',
  }
);

const UserLinkedAccountsSettings = () => {
  const intl = useIntl();
  const settings = useSettings();
  const router = useRouter();
  const { user } = useUser({ id: Number(router.query.userId) });

  const applicationName = settings.currentSettings.applicationTitle;
  const hasPlexAccount = user?.userType === UserType.PLEX && user?.plexUsername;

  return (
    <>
      <PageTitle
        title={[
          intl.formatMessage(messages.linkedAccounts),
          intl.formatMessage(globalMessages.usersettings),
          user?.displayName,
        ]}
      />
      <div className="mb-6">
        <h3 className="heading">
          {intl.formatMessage(messages.linkedAccounts)}
        </h3>
        <h6 className="description">
          {intl.formatMessage(messages.linkedAccountsHint, {
            applicationName,
          })}
        </h6>
      </div>
      {hasPlexAccount ? (
        <ul className="space-y-4">
          <li className="flex items-center gap-4 overflow-hidden rounded-lg bg-gray-100 px-4 py-5 shadow ring-1 ring-gray-300 dark:bg-gray-800/50 dark:ring-gray-700 sm:p-6">
            <div className="w-12">
              <div className="flex aspect-square h-full items-center justify-center rounded-full bg-neutral-200 dark:bg-neutral-800">
                <PlexLogo className="w-9" />
              </div>
            </div>
            <div>
              <div className="truncate text-sm font-bold text-gray-700 dark:text-gray-300">
                {ServerType.PLEX}
              </div>
              <div className="text-xl font-semibold text-gray-900 dark:text-white">
                {user?.plexUsername}
              </div>
            </div>
          </li>
        </ul>
      ) : (
        <div className="mt-4 text-center md:py-12">
          <h3 className="text-lg font-semibold text-gray-600 dark:text-gray-400">
            {intl.formatMessage(messages.noLinkedAccounts)}
          </h3>
        </div>
      )}
    </>
  );
};

export default UserLinkedAccountsSettings;
