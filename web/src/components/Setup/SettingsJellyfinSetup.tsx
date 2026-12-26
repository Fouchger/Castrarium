import Alert from '@app/components/Common/Alert';
import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import LibraryItem from '@app/components/Settings/LibraryItem';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import {
  ArrowPathIcon,
  MagnifyingGlassIcon,
  XMarkIcon,
} from '@heroicons/react/24/solid';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

// The Jellyfin equivalent of SettingsPlexSetup.tsx, trimmed further: the
// server connection itself (hostname/username/password) is already set by
// SetupJellyfinLogin, since Jellyfin's auth call doubles as the connection
// test (#296) -- this only covers library sync and the manual scan.
const messages = defineMessages('components.Setup', {
  settingUpJellyfinDescription: 'Connected to {name} ({url}).',
  toastJellyfinSyncFailure: 'Failed to sync Jellyfin libraries.',
  toggleLibraryFailure: 'Failed to update library.',
  jellyfinlibraries: 'Jellyfin Libraries',
  jellyfinlibrariesDescription:
    'The libraries Castrarium scans for titles. Click the button below if no libraries are listed.',
  scanning: 'Syncing\u2026',
  scan: 'Sync Libraries',
  manualscan: 'Manual Library Scan',
  manualscanDescription:
    "Normally, this will only be run once every 24 hours. Castrarium will check your Jellyfin server's recently added more aggressively. If this is your first time configuring Jellyfin, a one-time full manual library scan is recommended!",
  currentlibrary: 'Current Library: {name}',
  librariesRemaining: 'Libraries Remaining: {count}',
  startscan: 'Start Scan',
  cancelscan: 'Cancel Scan',
});

interface Library {
  id: string;
  name: string;
  enabled: boolean;
  type: 'movie' | 'show';
}

interface JellyfinSettingsResponse {
  name?: string;
  url?: string;
  libraries: Library[];
}

interface SyncStatus {
  running: boolean;
  progress: number;
  total: number;
  currentLibrary?: Library;
  libraries: Library[];
}

const SettingsJellyfinSetup = () => {
  const [isSyncing, setIsSyncing] = useState(false);
  const { data, error, mutate: revalidate } = useSWR<JellyfinSettingsResponse>(
    '/api/v1/settings/jellyfin'
  );
  const { data: dataSync, mutate: revalidateSync } = useSWR<SyncStatus>(
    '/api/v1/settings/jellyfin/sync',
    {
      refreshInterval: (latestData) => (latestData?.running ? 1000 : 10000),
    }
  );
  const intl = useIntl();
  const { addToast } = useToasts();

  const activeLibraries =
    data?.libraries?.filter((library) => library.enabled).map((library) => library.id) ??
    [];

  const syncLibraries = async () => {
    setIsSyncing(true);
    try {
      await axios.post('/api/v1/settings/jellyfin/library/sync');
    } catch {
      addToast(intl.formatMessage(messages.toastJellyfinSyncFailure), {
        autoDismiss: true,
        appearance: 'error',
      });
    } finally {
      setIsSyncing(false);
      revalidate();
    }
  };

  const startScan = async () => {
    await axios.post('/api/v1/settings/jellyfin/sync', { start: true });
    revalidateSync();
  };

  const cancelScan = async () => {
    await axios.post('/api/v1/settings/jellyfin/sync', { cancel: true });
    revalidateSync();
  };

  const toggleLibrary = async (libraryId: string) => {
    setIsSyncing(true);
    try {
      await axios.put(`/api/v1/settings/jellyfin/library/${libraryId}`, {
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
    return null;
  }

  return (
    <div className="p-2">
      <div className="mb-6">
        <div className="section">
          <Alert
            title={intl.formatMessage(messages.settingUpJellyfinDescription, {
              name: data?.name,
              url: data?.url,
            })}
            type="info"
          />
        </div>
      </div>
      <div className="mb-6 mt-10">
        <h3 className="heading">{intl.formatMessage(messages.jellyfinlibraries)}</h3>
        <p className="description">
          {intl.formatMessage(messages.jellyfinlibrariesDescription)}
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
                {dataSync?.running ? `${dataSync.progress} of ${dataSync.total}` : 'Not running'}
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
    </div>
  );
};

export default SettingsJellyfinSetup;
