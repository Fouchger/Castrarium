import Layout from '@app/components/Layout';
import { LanguageContext } from '@app/context/LanguageContext';
import { UserContext } from '@app/context/UserContext';
import { SettingsProvider } from '@app/context/SettingsContext';
import type { User } from '@app/hooks/useUser';
import '@app/styles/globals.css';
import { getApiInternalBaseUrl } from '@app/utils/urlHelper';
import '@fontsource-variable/inter';
import type { PublicSettingsResponse } from '@server/interfaces/api/settingsInterfaces';
import { MediaServerType } from '@server/constants/server';
import type { AvailableLocale } from '@server/types/languages';
import axios from 'axios';
import type { AppInitialProps, AppProps } from 'next/app';
import App from 'next/app';
import Head from 'next/head';
import { useRouter } from 'next/router';
import { useState } from 'react';
import { Toaster } from 'react-hot-toast';
import { IntlProvider } from 'react-intl';
import { SWRConfig } from 'swr';

// NOTE: this is a deliberately trimmed port of Seerr's _app.tsx. Full
// multi-locale support and the authenticated app shell (Layout, PWA
// install prompt, push notifications, status banner) are follow-up work —
// only what the Login page (and future ported pages) need is here.
// The redirect logic below (settings not initialized -> /setup, no user ->
// /login, already logged in on /login -> /) is copied as-is from upstream.

type NextAppComponentType = typeof App;

interface ExtendedAppProps extends AppProps {
  user?: User;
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
};

const CoreApp: Omit<NextAppComponentType, 'origGetInitialProps'> = ({
  Component,
  pageProps,
  user,
  currentSettings,
}: ExtendedAppProps) => {
  const [locale, setLocale] = useState<AvailableLocale>('en');
  const router = useRouter();
  const noLayout = /^\/(login|setup|resetpassword)/.test(router.pathname);

  return (
    <SWRConfig
      value={{
        fetcher: (url) => axios.get(url).then((res) => res.data),
        fallback: {
          '/api/v1/auth/me': user,
        },
      }}
    >
      <LanguageContext.Provider value={{ locale, setLocale }}>
      <IntlProvider locale="en" defaultLocale="en" messages={{}}>
        <SettingsProvider currentSettings={currentSettings}>
          <Head>
            <title>{currentSettings.applicationTitle}</title>
            <meta
              name="viewport"
              content="initial-scale=1, viewport-fit=cover, width=device-width"
            />
          </Head>
          {user ? (
            <UserContext initialUser={user}>
              {noLayout ? (
                <Component {...pageProps} />
              ) : (
                <Layout>
                  <Component {...pageProps} />
                </Layout>
              )}
            </UserContext>
          ) : (
            <Component {...pageProps} />
          )}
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

  return { ...appInitialProps, user, currentSettings };
};

export default CoreApp;
