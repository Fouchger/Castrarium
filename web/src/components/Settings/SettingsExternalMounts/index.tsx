import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Table from '@app/components/Common/Table';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { FolderPlusIcon, PlusIcon, TrashIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

// Lets an admin map an arbitrary host folder (e.g. a separate physical
// drive like /mnt/TB10a/movies) into the app and/or qbittorrent
// containers at /data/<name>, one to many — not a fixed set of
// categories. Unlike Root Folders, saving one of these actually changes
// what's mounted into a container (internal/dockerctl regenerates
// docker-compose.override.yml from the current list) and briefly
// recreates whichever container(s) it targets to apply that: Docker has
// no way to hot-add a bind mount to an already-running container.
const messages = defineMessages('components.Settings.SettingsExternalMounts', {
  heading: 'External Folders',
  description:
    'Map a folder on the Docker host (e.g. a separate drive like /mnt/TB10a/movies) into the app and/or qBittorrent containers at /data/<name>. Saving or removing a mapping briefly restarts whichever container(s) it applies to \u2014 Docker can\u2019t add a mount to an already-running container.',
  name: 'Name',
  namehint: 'Appears inside the container(s) at /data/<name>.',
  nameplaceholder: 'movies',
  hostpath: 'Host Path',
  hostpathhint:
    'The real path on the machine running Docker \u2014 not browsable here, since it isn\u2019t visible inside any container until this mapping exists.',
  hostpathplaceholder: '/mnt/TB10a/movies',
  containers: 'Containers',
  app: 'App',
  qbittorrent: 'qBittorrent',
  add: 'Add Mapping',
  addfailed: 'Unable to add this mapping: {error}',
  removefailed: 'Unable to remove this mapping: {error}',
  needsonecontainer: 'Select at least one of App or qBittorrent.',
  empty: 'No external folders mapped yet.',
});

interface ExternalMount {
  id: number;
  name: string;
  hostPath: string;
  mountApp: boolean;
  mountQbittorrent: boolean;
}

const SettingsExternalMounts = () => {
  const intl = useIntl();
  const { data: mounts, mutate } = useSWR<ExternalMount[]>(
    '/api/v1/settings/externalmounts'
  );
  const [name, setName] = useState('');
  const [hostPath, setHostPath] = useState('');
  const [mountApp, setMountApp] = useState(true);
  const [mountQbittorrent, setMountQbittorrent] = useState(true);
  const [error, setError] = useState('');
  const [isAdding, setIsAdding] = useState(false);

  const addMount = async () => {
    if (!name || !hostPath) return;
    if (!mountApp && !mountQbittorrent) {
      setError(intl.formatMessage(messages.needsonecontainer));
      return;
    }
    setIsAdding(true);
    setError('');
    try {
      await axios.post('/api/v1/settings/externalmounts', {
        name,
        hostPath,
        mountApp,
        mountQbittorrent,
      });
      setName('');
      setHostPath('');
      mutate();
    } catch (e) {
      const message = axios.isAxiosError(e)
        ? e.response?.data?.message ?? e.message
        : '';
      setError(intl.formatMessage(messages.addfailed, { error: message }));
    } finally {
      setIsAdding(false);
    }
  };

  const removeMount = async (id: number) => {
    setError('');
    try {
      await axios.delete(`/api/v1/settings/externalmounts/${id}`);
      mutate();
    } catch (e) {
      const message = axios.isAxiosError(e)
        ? e.response?.data?.message ?? e.message
        : '';
      setError(intl.formatMessage(messages.removefailed, { error: message }));
    }
  };

  return (
    <div className="section">
      <h4 className="text-lg font-medium">{intl.formatMessage(messages.heading)}</h4>
      <p className="description">{intl.formatMessage(messages.description)}</p>

      <div className="form-row mt-4">
        <label className="text-label">{intl.formatMessage(messages.name)}</label>
        <div className="form-input-area">
          <input
            type="text"
            value={name}
            placeholder={intl.formatMessage(messages.nameplaceholder)}
            onChange={(e) => setName(e.target.value)}
          />
          <p className="mt-1 text-sm text-gray-400">
            {intl.formatMessage(messages.namehint)}
          </p>
        </div>
      </div>

      <div className="form-row">
        <label className="text-label">{intl.formatMessage(messages.hostpath)}</label>
        <div className="form-input-area">
          <input
            type="text"
            value={hostPath}
            placeholder={intl.formatMessage(messages.hostpathplaceholder)}
            onChange={(e) => setHostPath(e.target.value)}
          />
          <p className="mt-1 text-sm text-gray-400">
            {intl.formatMessage(messages.hostpathhint)}
          </p>
        </div>
      </div>

      <div className="form-row">
        <label className="text-label">{intl.formatMessage(messages.containers)}</label>
        <div className="form-input-area flex items-center space-x-6">
          <label className="flex items-center space-x-2">
            <input
              type="checkbox"
              checked={mountApp}
              onChange={(e) => setMountApp(e.target.checked)}
            />
            <span>{intl.formatMessage(messages.app)}</span>
          </label>
          <label className="flex items-center space-x-2">
            <input
              type="checkbox"
              checked={mountQbittorrent}
              onChange={(e) => setMountQbittorrent(e.target.checked)}
            />
            <span>{intl.formatMessage(messages.qbittorrent)}</span>
          </label>
        </div>
      </div>

      <div className="form-row">
        <div className="form-input-area">
          <Button
            buttonType="primary"
            disabled={isAdding || !name || !hostPath}
            onClick={addMount}
          >
            <PlusIcon />
            <span>{intl.formatMessage(messages.add)}</span>
          </Button>
        </div>
        {error && <div className="error">{error}</div>}
      </div>

      {!mounts ? (
        <LoadingSpinner />
      ) : mounts.length === 0 ? (
        <div className="flex flex-col items-center justify-center rounded-lg border border-dashed border-gray-300 px-4 py-16 text-center dark:border-gray-600">
          <FolderPlusIcon className="mb-4 h-12 w-12 text-gray-500" />
          <p className="text-gray-600 dark:text-gray-400">{intl.formatMessage(messages.empty)}</p>
        </div>
      ) : (
        <Table>
          <thead>
            <tr>
              <Table.TH>{intl.formatMessage(messages.name)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.hostpath)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.containers)}</Table.TH>
              <Table.TH className="w-1/12 min-w-[8rem] whitespace-nowrap text-right" />
            </tr>
          </thead>
          <Table.TBody>
            {mounts.map((mount) => (
              <tr key={mount.id}>
                <Table.TD className="font-mono text-xs">/data/{mount.name}</Table.TD>
                <Table.TD className="font-mono text-xs">{mount.hostPath}</Table.TD>
                <Table.TD>
                  {[
                    mount.mountApp ? intl.formatMessage(messages.app) : null,
                    mount.mountQbittorrent
                      ? intl.formatMessage(messages.qbittorrent)
                      : null,
                  ]
                    .filter(Boolean)
                    .join(', ')}
                </Table.TD>
                <Table.TD alignText="right">
                  <Button buttonType="danger" onClick={() => removeMount(mount.id)}>
                    <TrashIcon />
                    <span>{intl.formatMessage(globalMessages.delete)}</span>
                  </Button>
                </Table.TD>
              </tr>
            ))}
          </Table.TBody>
        </Table>
      )}
    </div>
  );
};

export default SettingsExternalMounts;
