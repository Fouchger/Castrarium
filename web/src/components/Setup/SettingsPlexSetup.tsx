import Alert from '@app/components/Common/Alert';
import Button from '@app/components/Common/Button';
import { SmallLoadingSpinner } from '@app/components/Common/LoadingSpinner';
import defineMessages from '@app/utils/defineMessages';
import axios from 'axios';
import { useEffect, useState } from 'react';
import { FormattedMessage } from 'react-intl';
import useSWR, { mutate } from 'swr';

// A trimmed port of upstream's SettingsPlex (isSetupSettings mode): it has
// a full manual-override server picker, connection testing and a "Scan
// Libraries" button we don't replicate here — this auto-picks the first
// discovered server and lets the admin toggle which libraries to enable,
// which is all the Setup wizard itself needs.
const messages = defineMessages('components.Setup', {
  noservers: 'No Plex servers were found on this account.',
  selectserver: 'Select a Plex server',
  libraries: 'Libraries',
  nolibraries:
    'No libraries found. Select a server above, then enable at least one library to continue.',
});

interface PlexDevice {
  name: string;
  machineId: string;
  ip: string;
  port: number;
  useSsl: boolean;
}

interface Library {
  id: string;
  name: string;
  enabled: boolean;
  type: 'movie' | 'show';
}

interface PlexSettingsResponse {
  name: string;
  ip: string;
  port: number;
  useSsl: boolean;
  libraries: Library[];
}

const SettingsPlexSetup = () => {
  const [selecting, setSelecting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { data: devices } = useSWR<PlexDevice[]>('/api/v1/settings/plex/devices');
  const { data: plexSettings } = useSWR<PlexSettingsResponse>(
    '/api/v1/settings/plex'
  );

  useEffect(() => {
    if (
      devices &&
      devices.length > 0 &&
      plexSettings &&
      !plexSettings.ip &&
      !selecting
    ) {
      selectServer(devices[0]);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [devices, plexSettings]);

  const selectServer = async (device: PlexDevice) => {
    setSelecting(true);
    setError(null);
    try {
      await axios.post('/api/v1/settings/plex', device);
      mutate('/api/v1/settings/plex');
    } catch {
      setError('Unable to connect to that Plex server.');
    } finally {
      setSelecting(false);
    }
  };

  const toggleLibrary = async (library: Library) => {
    if (!plexSettings) return;
    const libraries = plexSettings.libraries.map((l) =>
      l.id === library.id ? { id: l.id, enabled: !l.enabled } : { id: l.id, enabled: l.enabled }
    );
    mutate(
      '/api/v1/settings/plex',
      {
        ...plexSettings,
        libraries: plexSettings.libraries.map((l) =>
          l.id === library.id ? { ...l, enabled: !l.enabled } : l
        ),
      },
      false
    );
    await axios.post('/api/v1/settings/plex/libraries', { libraries });
    mutate('/api/v1/settings/plex');
  };

  return (
    <div className="p-2">
      {error && <Alert title={error} type="error" />}

      {devices && devices.length === 0 && (
        <Alert title={<FormattedMessage {...messages.noservers} />} type="error" />
      )}

      {devices && devices.length > 1 && (
        <div className="mb-4">
          <label className="mb-2 block text-sm font-medium">
            <FormattedMessage {...messages.selectserver} />
          </label>
          <select
            className="w-full rounded-md border border-gray-600 bg-gray-800 py-2 px-3 text-white"
            value={plexSettings?.name ?? ''}
            onChange={(e) => {
              const device = devices.find((d) => d.name === e.target.value);
              if (device) selectServer(device);
            }}
          >
            {devices.map((d) => (
              <option key={d.machineId} value={d.name}>
                {d.name}
              </option>
            ))}
          </select>
        </div>
      )}

      {selecting && (
        <div className="flex justify-center py-4">
          <SmallLoadingSpinner />
        </div>
      )}

      {plexSettings && plexSettings.ip && (
        <div>
          <h3 className="mb-2 text-lg font-bold">
            <FormattedMessage {...messages.libraries} />
          </h3>
          {plexSettings.libraries.length === 0 ? (
            <p className="text-sm text-gray-400">
              <FormattedMessage {...messages.nolibraries} />
            </p>
          ) : (
            <ul className="divide-y divide-gray-700 rounded-md border border-gray-700">
              {plexSettings.libraries.map((library) => (
                <li
                  key={library.id}
                  className="flex items-center justify-between px-4 py-2"
                >
                  <span>
                    {library.name}{' '}
                    <span className="text-xs text-gray-400">
                      ({library.type})
                    </span>
                  </span>
                  <input
                    type="checkbox"
                    checked={library.enabled}
                    onChange={() => toggleLibrary(library)}
                  />
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  );
};

export default SettingsPlexSetup;
