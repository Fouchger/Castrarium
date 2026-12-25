import Layout from '@app/components/Layout';
import { LanguageContext } from '@app/context/LanguageContext';
import { UserContext } from '@app/context/UserContext';
import { SettingsProvider } from '@app/context/SettingsContext';
import ThemeEffect from '@app/context/ThemeContext';
import type { User } from '@app/hooks/useUser';
import '@app/styles/globals.css';
import { getApiInternalBaseUrl } from '@app/utils/urlHelper';
import '@fontsource-variable/inter';
import 'country-flag-icons/3x2/flags.css';
import type { PublicSettingsResponse } from '@server/interfaces/api/settingsInterfaces';
import { MediaServerType } from '@server/constants/server';
import type { AvailableLocale } from '@server/types/languages';
import axios from 'axios';
import type { AppInitialProps, AppProps } from 'next/app';
import App from 'next/app';
import Head from 'next/head';
import { useRouter } from 'next/router';
import { useEffect, useState } from 'react';
import { Toaster } from 'react-hot-toast';
import { IntlProvider } from 'react-intl';
import { SWRConfig } from 'swr';

// NOTE: this is a deliberately trimmed port of Seerr's _app.tsx. The
// authenticated app shell (PWA install prompt, push notifications, status
// banner) is follow-up work — only what ported pages need is here. Locale
// loading below is the real thing: these are upstream's own compiled
// react-intl catalogs (web/src/i18n/locale/*.json), and our defineMessages
// calls use the same 'components.Foo.Bar' id scheme as upstream, so a
// message resolves to a real translation wherever we've ported the screen
// it lives on, and falls back to its inline English defaultMessage
// everywhere else (untranslated string, or a page not yet ported).
// The redirect logic below (settings not initialized -> /setup, no user ->
// /login, already logged in on /login -> /) is copied as-is from upstream.

// eslint-disable-next-line @typescript-eslint/no-explicit-any
const loadLocaleData = (locale: AvailableLocale): Promise<any> => {
  switch (locale) {
    case 'ar':
      return import('../i18n/locale/ar.json');
    case 'bg':
      return import('../i18n/locale/bg.json');
    case 'ca':
      return import('../i18n/locale/ca.json');
    case 'cs':
      return import('../i18n/locale/cs.json');
    case 'da':
      return import('../i18n/locale/da.json');
    case 'de':
      return import('../i18n/locale/de.json');
    case 'el':
      return import('../i18n/locale/el.json');
    case 'es':
      return import('../i18n/locale/es.json');
    case 'es-MX':
      return import('../i18n/locale/es_MX.json');
    case 'et':
      return import('../i18n/locale/et.json');
    case 'fi':
      return import('../i18n/locale/fi.json');
    case 'fr':
      return import('../i18n/locale/fr.json');
    case 'he':
      return import('../i18n/locale/he.json');
    case 'hi':
      return import('../i18n/locale/hi.json');
    case 'hr':
      return import('../i18n/locale/hr.json');
    case 'hu':
      return import('../i18n/locale/hu.json');
    case 'it':
      return import('../i18n/locale/it.json');
    case 'ja':
      return import('../i18n/locale/ja.json');
    case 'ko':
      return import('../i18n/locale/ko.json');
    case 'lb':
      return import('../i18n/locale/lb.json');
    case 'lt':
      return import('../i18n/locale/lt.json');
    case 'nb-NO':
      return import('../i18n/locale/nb_NO.json');
    case 'nl':
      return import('../i18n/locale/nl.json');
    case 'pl':
      return import('../i18n/locale/pl.json');
    case 'pt-BR':
      return import('../i18n/locale/pt_BR.json');
    case 'pt-PT':
      return import('../i18n/locale/pt_PT.json');
    case 'ro':
      return import('../i18n/locale/ro.json');
    case 'ru':
      return import('../i18n/locale/ru.json');
    case 'sq':
      return import('../i18n/locale/sq.json');
    case 'sr':
      return import('../i18n/locale/sr.json');
    case 'sv':
      return import('../i18n/locale/sv.json');
    case 'tr':
      return import('../i18n/locale/tr.json');
    case 'uk':
      return import('../i18n/locale/uk.json');
    case 'vi':
      return import('../i18n/locale/vi.json');
    case 'zh-CN':
      return import('../i18n/locale/zh_Hans.json');
    case 'zh-TW':
      return import('../i18n/locale/zh_Hant.json');
    default:
      return import('../i18n/locale/en.json');
  }
};

type NextAppComponentType = typeof App;
type MessagesType = Record<string, string>;

interface ExtendedAppProps extends AppProps {
  user?: User;
  messages: MessagesType;
  locale: AvailableLocale;
  currentSettings: PublicSettingsResponse;
}

const defaultSettings: PublicSettingsResponse = {
  initialized: false,
  applicationTitle: 'Castrarium',
  applicationUrl: '',
  hideAvailable: false,
  hideBlocklisted: false,
  hideRequested: false,
  localLogin: true,
  mediaServerLogin: true,
  movie4kEnabled: false,
  series4kEnabled: false,
  discoverRegion: '',
  streamingRegion: '',
  originalLanguage: '',
  mediaServerType: MediaServerType.NOT_CONFIGURED,
  partialRequestsEnabled: true,
  enableSpecialEpisodes: false,
  cacheImages: false,
  vapidPublic: '',
  enablePushRegistration: false,
  locale: 'en',
  emailEnabled: false,
  newPlexLogin: true,
  youtubeUrl: '',
  versionCheck: true,
  plexClientIdentifier: '',
  theme: 'dark',
  colorImpairedMode: false,
  uiSettings: {
    calendarFirstDayOfWeek: 'sunday',
    calendarWeekColumnHeader: 'dayDate',
    movieRuntimeFormat: 'minutes',
    shortDateFormat: 'monthDayYear',
    longDateFormat: 'dayMonthYear',
    timeFormat: '12h',
    showRelativeDates: true,
  },
};

const CoreApp: Omit<NextAppComponentType, 'origGetInitialProps'> = ({
  Component,
  pageProps,
  user,
  messages,
  locale,
  currentSettings,
}: ExtendedAppProps) => {
  const [loadedMessages, setMessages] = useState<MessagesType>(messages);
  const [currentLocale, setLocale] = useState<AvailableLocale>(locale);
  const router = useRouter();
  const noLayout = /^\/(login|setup|resetpassword)/.test(router.pathname);

  useEffect(() => {
    loadLocaleData(currentLocale).then(setMessages);
  }, [currentLocale]);

  return (
    <SWRConfig
      value={{
        fetcher: (url) => axios.get(url).then((res) => res.data),
        fallback: {
          '/api/v1/auth/me': user,
        },
      }}
    >
      <LanguageContext.Provider value={{ locale: currentLocale, setLocale }}>
      <IntlProvider
        locale={currentLocale}
        defaultLocale="en"
        messages={loadedMessages}
      >
        <SettingsProvider currentSettings={currentSettings}>
          <ThemeEffect />
          <Head>
            <title>{currentSettings.applicationTitle}</title>
            <meta
              name="viewport"
              content="initial-scale=1, viewport-fit=cover, width=device-width"
            />
          </Head>
          <UserContext initialUser={user}>
            {noLayout ? (
              <Component {...pageProps} />
            ) : (
              <Layout>
                <Component {...pageProps} />
              </Layout>
            )}
          </UserContext>
          <Toaster
            position="top-right"
            toastOptions={{ duration: 4000 }}
            containerStyle={{
              zIndex: 10000,
              paddingTop: 'env(safe-area-inset-top)',
            }}
          />
        </SettingsProvider>
      </IntlProvider>
      </LanguageContext.Provider>
    </SWRConfig>
  );
};

CoreApp.getInitialProps = async (initialProps) => {
  const { ctx, router } = initialProps;
  let user: User | undefined = undefined;
  let currentSettings: PublicSettingsResponse = defaultSettings;

  if (ctx.res) {
    const response = await axios.get<PublicSettingsResponse>(
      `${getApiInternalBaseUrl()}/api/v1/settings/public`
    );
    currentSettings = response.data;

    if (!currentSettings.initialized) {
      if (!router.pathname.match(/(setup|login\/plex)/)) {
        ctx.res.writeHead(307, { Location: '/setup' });
        ctx.res.end();
      }
    } else {
      try {
        const meResponse = await axios.get<User>(
          `${getApiInternalBaseUrl()}/api/v1/auth/me`,
          {
            headers:
              ctx.req && ctx.req.headers.cookie
                ? { cookie: ctx.req.headers.cookie }
                : undefined,
          }
        );
        user = meResponse.data;

        if (router.pathname.match(/(setup|login)/)) {
          ctx.res.writeHead(307, { Location: '/' });
          ctx.res.end();
        }
      } catch {
        if (!router.pathname.match(/(login|setup|resetpassword)/)) {
          ctx.res.writeHead(307, { Location: '/login' });
          ctx.res.end();
        }
      }
    }
  }

  const appInitialProps: AppInitialProps =
    await App.getInitialProps(initialProps);

  const locale = (user?.settings?.locale ||
    currentSettings.locale ||
    'en') as AvailableLocale;
  const messages = await loadLocaleData(locale);

  return { ...appInitialProps, user, messages, locale, currentSettings };
};

export default CoreApp;
