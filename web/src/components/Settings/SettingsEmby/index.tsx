// The Emby equivalent of Settings/SettingsJellyfin (#297): same trim as
// SettingsEmbySetup.tsx relative to SettingsJellyfinSetup.tsx, since Emby
// shares Jellyfin's connection shape (one server URL, no plex.tv-style
// discovery) and has no Tautulli equivalent either.
import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import LibraryItem from '@app/components/Settings/LibraryItem';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownOnSquareIcon } from '@heroicons/react/24/outline';
import {
  ArrowPathIcon,
  MagnifyingGlassIcon,
  XMarkIcon,
} from '@heroicons/react/24/solid';
import axios from 'axios';
import { Field, Formik } from 'formik';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import * as Yup from 'yup';

const messages = defineMessages('components.Settings', {
  emby: 'Emby',
  embysettings: 'Emby Settings',
  embysettingsDescription:
    'Configure the settings for your Emby server. Castrarium scans your Emby libraries to determine content availability.',
  serverUrl: 'Server URL',
  toastEmbySyncFailure: 'Failed to sync Emby libraries.',
  toggleLibraryFailure: 'Failed to update library.',
  toastEmbyConnecting: 'Attempting to connect to Emby\u2026',
  toastEmbyConnectingSuccess: 'Emby connection established successfully!',
  toastEmbyConnectingFailure: 'Failed to connect to Emby.',
  embylibraries: 'Emby Libraries',
  embylibrariesDescription:
    'The libraries Castrarium scans for titles. Save your Emby connection settings, then click the button below if no libraries are listed.',
  scanning: 'Syncing\u2026',
  scan: 'Sync Libraries',
  manualscan: 'Manual Library Scan',
  manualscanDescription:
    "Normally, this will only be run once every 24 hours. Castrarium will check your Emby server's recently added more aggressively. If this is your first time configuring Emby, a one-time full manual library scan is recommended!",
  notrunning: 'Not Running',
  currentlibrary: 'Current Library: {name}',
  librariesRemaining: 'Libraries Remaining: {count}',
  startscan: 'Start Scan',
  cancelscan: 'Cancel Scan',
  validationServerUrlRequired: 'You must provide a valid server URL',
});

interface Library {
  id: string;
  name: string;
  enabled: boolean;
}

interface SyncStatus {
  running: boolean;
  progress: number;
  total: number;
  currentLibrary?: Library;
  libraries: Library[];
}

interface EmbySettingsResponse {
  name?: string;
  url?: string;
  libraries: Library[];
}

const SettingsEmby = () => {
  const [isSyncing, setIsSyncing] = useState(false);
  const {
    data,
    error,
    mutate: revalidate,
  } = useSWR<EmbySettingsResponse>('/api/v1/settings/emby');
  const { data: dataSync, mutate: revalidateSync } = useSWR<SyncStatus>(
    '/api/v1/settings/emby/sync',
    {
      refreshInterval: (latestData) => (latestData?.running ? 1000 : 10000),
    }
  );
  const intl = useIntl();
  const { addToast, removeToast } = useToasts();

  const EmbySettingsSchema = Yup.object().shape({
    url: Yup.string()
      .nullable()
      .required(intl.formatMessage(messages.validationServerUrlRequired)),
  });

  const activeLibraries =
    data?.libraries?.filter((library) => library.enabled).map((library) => library.id) ??
    [];

  const syncLibraries = async () => {
    setIsSyncing(true);
    try {
      await axios.post('/api/v1/settings/emby/library/sync');
    } catch {
      addToast(intl.formatMessage(messages.toastEmbySyncFailure), {
        autoDismiss: true,
        appearance: 'error',
      });
    } finally {
      setIsSyncing(false);
      revalidate();
    }
  };

  const startScan = async () => {
    await axios.post('/api/v1/settings/emby/sync', { start: true });
    revalidateSync();
  };

  const cancelScan = async () => {
    await axios.post('/api/v1/settings/emby/sync', { cancel: true });
    revalidateSync();
  };

  const toggleLibrary = async (libraryId: string) => {
    setIsSyncing(true);
    try {
      await axios.put(`/api/v1/settings/emby/library/${libraryId}`, {
        enabled: !activeLibraries.includes(libraryId),
      });
    } catch {
      addToast(intl.formatMessage(messages.toggleLibraryFailure), {
        autoDismiss: true,
        appearance: 'error',
      });
    } finally {
      setIsSyncing(false);
      revalidate();
    }
  };

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  return (
    <>
      <PageTitle
        title={[
          intl.formatMessage(messages.emby),
          intl.formatMessage(globalMessages.settings),
        ]}
      />
      <div className="mb-6">
        <h3 className="heading">{intl.formatMessage(messages.embysettings)}</h3>
        <p className="description">
          {intl.formatMessage(messages.embysettingsDescription)}
        </p>
      </div>
      <Formik
        initialValues={{ url: data?.url }}
        validationSchema={EmbySettingsSchema}
        validateOnMount={true}
        enableReinitialize
        onSubmit={async (values) => {
          let toastId: string | null = null;
          try {
            addToast(
              intl.formatMessage(messages.toastEmbyConnecting),
              { autoDismiss: false, appearance: 'info' },
              (id) => {
                toastId = id;
              }
            );
            await axios.post('/api/v1/settings/emby', { url: values.url });
            syncLibraries();
            if (toastId) {
              removeToast(toastId);
            }
            addToast(intl.formatMessage(messages.toastEmbyConnectingSuccess), {
              autoDismiss: true,
              appearance: 'success',
            });
          } catch {
            if (toastId) {
              removeToast(toastId);
            }
            addToast(intl.formatMessage(messages.toastEmbyConnectingFailure), {
              autoDismiss: true,
              appearance: 'error',
            });
          } finally {
            revalidate();
          }
        }}
      >
        {({ errors, touched, handleSubmit, isSubmitting, isValid }) => (
          <form className="section" onSubmit={handleSubmit}>
            <div className="form-row">
              <label htmlFor="url" className="text-label">
                {intl.formatMessage(messages.serverUrl)}
                <span className="label-required">*</span>
              </label>
              <div className="form-input-area">
                <div className="form-input-field">
                  <Field
                    type="text"
                    inputMode="url"
                    id="url"
                    name="url"
                    placeholder="http://emby.example.com:8096"
                  />
                </div>
                {errors.url && touched.url && typeof errors.url === 'string' && (
                  <div className="error">{errors.url}</div>
                )}
              </div>
            </div>
            <div className="actions">
              <div className="flex justify-end">
                <span className="ml-3 inline-flex rounded-md shadow-sm">
                  <Button buttonType="primary" type="submit" disabled={isSubmitting || !isValid}>
                    <ArrowDownOnSquareIcon />
                    <span>
                      {isSubmitting
                        ? intl.formatMessage(globalMessages.saving)
                        : intl.formatMessage(globalMessages.save)}
                    </span>
                  </Button>
                </span>
              </div>
            </div>
          </form>
        )}
      </Formik>
      <div className="mb-6 mt-10">
        <h3 className="heading">{intl.formatMessage(messages.embylibraries)}</h3>
        <p className="description">
          {intl.formatMessage(messages.embylibrariesDescription)}
        </p>
      </div>
      <div className="section">
        <Button onClick={() => syncLibraries()} disabled={isSyncing || !data?.url}>
          <ArrowPathIcon
            className={isSyncing ? 'animate-spin' : ''}
            style={{ animationDirection: 'reverse' }}
          />
          <span>
            {isSyncing ? intl.formatMessage(messages.scanning) : intl.formatMessage(messages.scan)}
          </span>
        </Button>
        <ul className="mt-6 grid grid-cols-1 gap-5 sm:grid-cols-2 sm:gap-6 lg:grid-cols-4">
          {data?.libraries?.map((library) => (
            <LibraryItem
              name={library.name}
              isEnabled={library.enabled}
              key={`setting-library-${library.id}`}
              onToggle={() => toggleLibrary(library.id)}
            />
          ))}
        </ul>
      </div>
      <div className="mb-6 mt-10">
        <h3 className="heading">{intl.formatMessage(messages.manualscan)}</h3>
        <p className="description">{intl.formatMessage(messages.manualscanDescription)}</p>
      </div>
      <div className="section">
        <div className="rounded-md bg-gray-100 p-4 dark:bg-gray-800">
          <div className="relative mb-6 h-8 w-full overflow-hidden rounded-full bg-gray-300 dark:bg-gray-600">
            {dataSync?.running && (
              <div
                className="h-8 bg-indigo-600 transition-all duration-200 ease-in-out"
                style={{
                  width: `${Math.round((dataSync.progress / dataSync.total) * 100)}%`,
                }}
              />
            )}
            <div className="absolute inset-0 flex h-8 w-full items-center justify-center text-sm">
              <span>
                {dataSync?.running
                  ? `${dataSync.progress} of ${dataSync.total}`
                  : intl.formatMessage(messages.notrunning)}
              </span>
            </div>
          </div>
          <div className="flex w-full flex-col sm:flex-row">
            {dataSync?.running && (
              <>
                {dataSync.currentLibrary && (
                  <div className="mb-2 mr-0 flex items-center sm:mb-0 sm:mr-2">
                    <Badge>
                      {intl.formatMessage(messages.currentlibrary, {
                        name: dataSync.currentLibrary.name,
                      })}
                    </Badge>
                  </div>
                )}
                <div className="flex items-center">
                  <Badge badgeType="warning">
                    {intl.formatMessage(messages.librariesRemaining, {
                      count: dataSync.currentLibrary
                        ? dataSync.libraries.slice(
                            dataSync.libraries.findIndex(
                              (library) => library.id === dataSync.currentLibrary?.id
                            ) + 1
                          ).length
                        : 0,
                    })}
                  </Badge>
                </div>
              </>
            )}
            <div className="flex-1 text-right">
              {!dataSync?.running ? (
                <Button
                  buttonType="warning"
                  onClick={() => startScan()}
                  disabled={isSyncing || !activeLibraries.length}
                >
                  <MagnifyingGlassIcon />
                  <span>{intl.formatMessage(messages.startscan)}</span>
                </Button>
              ) : (
                <Button buttonType="danger" onClick={() => cancelScan()}>
                  <XMarkIcon />
                  <span>{intl.formatMessage(messages.cancelscan)}</span>
                </Button>
              )}
            </div>
          </div>
        </div>
      </div>
    </>
  );
};

export default SettingsEmby;
