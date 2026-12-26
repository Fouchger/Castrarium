import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Table from '@app/components/Common/Table';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { FolderIcon, PlusIcon, TrashIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

// Radarr's own Root Folders: paths the app container can see (mounted via
// docker-compose.yml's /data volume), registered here so Library Import
// and Add Movie can pick where a title's files live. Supports several
// movie mounts the same way Settings > Downloaders configures qbittorrent.
//
// mediaType (#330) says which library a folder is for, so Movie/Series
// Library Import and auto-approval (internal/httpapi/root_folder_default.go)
// don't have to guess from the folder's own name. It defaults to "other"
// for folders registered before this field existed — those can be tagged
// here without removing and re-adding them.
const messages = defineMessages('components.Settings.SettingsRootFolders', {
  heading: 'Root Folders',
  description:
    'A path must already be mounted into the app container before it can be added here \u2014 see docker-compose.yml\u2019s /data volume. Castrarium never creates a Docker mount on its own. Tag each folder with what it holds so Library Import and auto-approval use the right one \u2014 there is no music library yet, so a folder mapped for music has nothing in Castrarium to use it.',
  path: 'Path',
  mediatype: 'Type',
  mediatypemovie: 'Movies',
  mediatypetv: 'TV Series',
  mediatypeother: 'Other',
  freespace: 'Free Space',
  status: 'Status',
  accessible: 'Accessible',
  notaccessible: 'Not Accessible',
  addpath: 'Add Root Folder',
  pathplaceholder: '/data/media',
  addfailed: 'Unable to add this root folder: {error}',
  removefailed: 'Unable to remove this root folder.',
  updatefailed: 'Unable to update this root folder\u2019s type.',
  empty: 'No root folders registered yet.',
});

interface RootFolder {
  id: number;
  path: string;
  mediaType: 'movie' | 'tv' | 'other';
  accessible: boolean;
  freeSpaceBytes: number;
}

const formatSize = (bytes: number) => {
  if (!bytes) return '\u2014';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  return `${value.toFixed(1)} ${units[unit]}`;
};

const SettingsRootFolders = () => {
  const intl = useIntl();
  const { data: folders, mutate } = useSWR<RootFolder[]>('/api/v1/rootfolder');
  const [newPath, setNewPath] = useState('');
  const [newMediaType, setNewMediaType] = useState<'movie' | 'tv' | 'other'>('movie');
  const [error, setError] = useState('');
  const [isAdding, setIsAdding] = useState(false);

  const mediaTypeLabel = (mediaType: RootFolder['mediaType']) => {
    switch (mediaType) {
      case 'movie':
        return intl.formatMessage(messages.mediatypemovie);
      case 'tv':
        return intl.formatMessage(messages.mediatypetv);
      default:
        return intl.formatMessage(messages.mediatypeother);
    }
  };

  const addFolder = async () => {
    if (!newPath) return;
    setIsAdding(true);
    setError('');
    try {
      await axios.post('/api/v1/rootfolder', { path: newPath, mediaType: newMediaType });
      setNewPath('');
      mutate();
    } catch (e) {
      setError(axios.isAxiosError(e) ? e.response?.data?.message ?? e.message : '');
    } finally {
      setIsAdding(false);
    }
  };

  const removeFolder = async (id: number) => {
    try {
      await axios.delete(`/api/v1/rootfolder/${id}`);
      mutate();
    } catch {
      setError(intl.formatMessage(messages.removefailed));
    }
  };

  const retagFolder = async (id: number, mediaType: RootFolder['mediaType']) => {
    try {
      await axios.patch(`/api/v1/rootfolder/${id}`, { mediaType });
      mutate();
    } catch {
      setError(intl.formatMessage(messages.updatefailed));
    }
  };

  return (
    <div className="section">
      <h4 className="text-lg font-medium">{intl.formatMessage(messages.heading)}</h4>
      <p className="description">{intl.formatMessage(messages.description)}</p>

      <div className="form-row mt-4">
        <label className="text-label">{intl.formatMessage(messages.path)}</label>
        <div className="form-input-area flex items-center space-x-2">
          <input
            type="text"
            value={newPath}
            placeholder={intl.formatMessage(messages.pathplaceholder)}
            onChange={(e) => setNewPath(e.target.value)}
          />
          <select
            value={newMediaType}
            onChange={(e) => setNewMediaType(e.target.value as RootFolder['mediaType'])}
          >
            <option value="movie">{intl.formatMessage(messages.mediatypemovie)}</option>
            <option value="tv">{intl.formatMessage(messages.mediatypetv)}</option>
            <option value="other">{intl.formatMessage(messages.mediatypeother)}</option>
          </select>
          <Button buttonType="primary" disabled={isAdding || !newPath} onClick={addFolder}>
            <PlusIcon />
            <span>{intl.formatMessage(messages.addpath)}</span>
          </Button>
        </div>
        {error && (
          <div className="error">{intl.formatMessage(messages.addfailed, { error })}</div>
        )}
      </div>

      {!folders ? (
        <LoadingSpinner />
      ) : folders.length === 0 ? (
        <div className="flex flex-col items-center justify-center rounded-lg border border-dashed border-gray-300 px-4 py-16 text-center dark:border-gray-600">
          <FolderIcon className="mb-4 h-12 w-12 text-gray-500" />
          <p className="text-gray-600 dark:text-gray-400">{intl.formatMessage(messages.empty)}</p>
        </div>
      ) : (
        <Table>
          <thead>
            <tr>
              <Table.TH>{intl.formatMessage(messages.path)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.mediatype)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.freespace)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.status)}</Table.TH>
              <Table.TH className="w-1/12 min-w-[8rem] whitespace-nowrap text-right" />
            </tr>
          </thead>
          <Table.TBody>
            {folders.map((folder) => (
              <tr key={folder.id}>
                <Table.TD className="font-mono text-xs">{folder.path}</Table.TD>
                <Table.TD>
                  <select
                    value={folder.mediaType}
                    aria-label={mediaTypeLabel(folder.mediaType)}
                    onChange={(e) =>
                      retagFolder(folder.id, e.target.value as RootFolder['mediaType'])
                    }
                  >
                    <option value="movie">{intl.formatMessage(messages.mediatypemovie)}</option>
                    <option value="tv">{intl.formatMessage(messages.mediatypetv)}</option>
                    <option value="other">{intl.formatMessage(messages.mediatypeother)}</option>
                  </select>
                </Table.TD>
                <Table.TD>{formatSize(folder.freeSpaceBytes)}</Table.TD>
                <Table.TD>
                  {folder.accessible
                    ? intl.formatMessage(messages.accessible)
                    : intl.formatMessage(messages.notaccessible)}
                </Table.TD>
                <Table.TD alignText="right">
                  <Button buttonType="danger" onClick={() => removeFolder(folder.id)}>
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

export default SettingsRootFolders;
