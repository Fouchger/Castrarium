import PageTitle from '@app/components/Common/PageTitle';
import type { SettingsRoute } from '@app/components/Common/SettingsTabs';
import SettingsTabs from '@app/components/Common/SettingsTabs';
import defineMessages from '@app/utils/defineMessages';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Indexers', {
  indexers: 'Indexers',
  search: 'Search',
  history: 'History',
});

// Sub-nav for the Indexers section, mirroring Prowlarr's own left-hand
// Indexers/Search/History grouping, reusing the same SettingsTabs component
// Settings already uses so both sections share one look and feel.
const IndexersLayout = ({ children }: { children: React.ReactNode }) => {
  const intl = useIntl();
  const routes: SettingsRoute[] = [
    {
      text: intl.formatMessage(messages.indexers),
      route: '/indexers',
      regex: /^\/indexers\/?$/,
    },
    {
      text: intl.formatMessage(messages.search),
      route: '/indexers/search',
      regex: /^\/indexers\/search/,
    },
    {
      text: intl.formatMessage(messages.history),
      route: '/indexers/history',
      regex: /^\/indexers\/history/,
    },
  ];

  return (
    <>
      <PageTitle title={intl.formatMessage(messages.indexers)} />
      <div className="mt-6">
        <SettingsTabs settingsRoutes={routes} />
      </div>
      <div className="mt-10 text-white">{children}</div>
    </>
  );
};

export default IndexersLayout;
