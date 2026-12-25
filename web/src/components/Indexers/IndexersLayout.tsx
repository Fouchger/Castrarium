import PageTitle from '@app/components/Common/PageTitle';
import defineMessages from '@app/utils/defineMessages';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Indexers', {
  indexers: 'Indexers',
});

// Indexers/Search/History now live in the sidebar's own collapsible
// Indexers group (web/src/components/Layout/Sidebar) instead of this
// component's own top tab strip — removed in favour of that, the same
// change Settings' own subpages went through (see SettingsLayout).
const IndexersLayout = ({ children }: { children: React.ReactNode }) => {
  const intl = useIntl();

  return (
    <>
      <PageTitle title={intl.formatMessage(messages.indexers)} />
      <div className="mt-6 text-gray-900 dark:text-white">{children}</div>
    </>
  );
};

export default IndexersLayout;
