// Settings' own subpages now live in the sidebar's collapsible Settings
// group (web/src/components/Layout/Sidebar), the same way Discover &
// Request and Downloaders already did, instead of this component's own
// top tab strip — removed in favour of that. Un-hiding a subpage here is
// no longer the gate; it's un-hiding it in the sidebar's settingsGroupLinks
// (per this project's rule that every URL we expose must actually work,
// not 404).
import PageTitle from '@app/components/Common/PageTitle';
import globalMessages from '@app/i18n/globalMessages';
import { useIntl } from 'react-intl';

type SettingsLayoutProps = {
  children: React.ReactNode;
};

const SettingsLayout = ({ children }: SettingsLayoutProps) => {
  const intl = useIntl();

  return (
    <>
      <PageTitle title={intl.formatMessage(globalMessages.settings)} />
      <div className="mt-6 text-gray-900 dark:text-white">{children}</div>
    </>
  );
};

export default SettingsLayout;
