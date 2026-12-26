import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Modal from '@app/components/Common/Modal';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import { Transition } from '@headlessui/react';
import {
  ChevronRightIcon,
  FolderIcon,
  FolderPlusIcon,
} from '@heroicons/react/24/solid';
import axios from 'axios';
import { useEffect, useState } from 'react';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Common.FolderBrowser', {
  title: 'Select Folder',
  noSubfolders: 'No subfolders here.',
  newFolderPlaceholder: 'New folder name',
  create: 'Create',
  selectFolder: 'Select This Folder',
  loadFailure: 'Unable to browse that folder: {error}',
  createFailure: 'Unable to create that folder: {error}',
});

interface BrowseResponse {
  path: string;
  parent: string | null;
  directories: string[];
}

interface FolderBrowserProps {
  isOpen: boolean;
  initialPath?: string;
  // Browse the Docker host's folders (read-only, /mnt and /srv) instead of
  // this container's own filesystem.
  hostFilesystem?: boolean;
  onSelect: (path: string) => void;
  onClose: () => void;
}

const FolderBrowser = ({
  isOpen,
  initialPath,
  hostFilesystem,
  onSelect,
  onClose,
}: FolderBrowserProps) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const [data, setData] = useState<BrowseResponse | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [newFolderName, setNewFolderName] = useState('');
  const [isCreating, setIsCreating] = useState(false);

  const browse = async (path?: string) => {
    setIsLoading(true);
    setLoadError('');
    try {
      const response = await axios.get<BrowseResponse>(
        '/api/v1/settings/filesystem/browse',
        { params: { path, root: hostFilesystem ? 'host' : undefined } }
      );
      setData(response.data);
    } catch (e) {
      const error = axios.isAxiosError(e)
        ? e.response?.data?.message ?? e.message
        : '';
      addToast(intl.formatMessage(messages.loadFailure, { error }), {
        appearance: 'error',
        autoDismiss: true,
      });
      // The field's current value may point to a path that no longer
      // exists on disk -- fall back to the default root instead of
      // leaving the picker stuck on a permanent loading spinner (data
      // never gets set, so isLoading alone can't end the loading state).
      if (path) {
        await browse();
        return;
      }
      setLoadError(error);
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    if (isOpen) {
      setNewFolderName('');
      browse(initialPath);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isOpen]);

  const createFolder = async () => {
    if (!data || !newFolderName.trim()) {
      return;
    }
    setIsCreating(true);
    const path = `${data.path.replace(/\/$/, '')}/${newFolderName.trim()}`;
    try {
      await axios.post('/api/v1/settings/filesystem/mkdir', { path });
      setNewFolderName('');
      await browse(path);
    } catch (e) {
      const error = axios.isAxiosError(e)
        ? e.response?.data?.message ?? e.message
        : '';
      addToast(intl.formatMessage(messages.createFailure, { error }), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setIsCreating(false);
    }
  };

  return (
    <Transition
      as="div"
      enter="transition-opacity duration-300"
      enterFrom="opacity-0"
      enterTo="opacity-100"
      leave="transition-opacity duration-300"
      leaveFrom="opacity-100"
      leaveTo="opacity-0"
      show={isOpen}
    >
      <Modal
        title={intl.formatMessage(messages.title)}
        subTitle={data?.path}
        onCancel={onClose}
        onOk={() => data && onSelect(data.path)}
        // "/" is only the list of browsable roots in host mode, not a choice.
        okDisabled={!data || (hostFilesystem && data.path === '/')}
        okText={intl.formatMessage(messages.selectFolder)}
      >
        <div className="max-h-96 min-h-[12rem] overflow-y-auto rounded-md border border-gray-300 bg-white dark:border-gray-700 dark:bg-gray-900">
          {!isLoading && !data && loadError ? (
            <p className="px-3 py-4 text-sm text-gray-500">{loadError}</p>
          ) : isLoading || !data ? (
            <div className="flex items-center justify-center py-8">
              <LoadingSpinner />
            </div>
          ) : (
            <>
              {data.parent !== null && (
                <button
                  type="button"
                  className="flex w-full items-center space-x-2 border-b border-gray-200 px-3 py-2 text-left text-sm text-gray-600 hover:bg-gray-100 dark:border-gray-700 dark:text-gray-300 dark:hover:bg-gray-800"
                  onClick={() => browse(data.parent ?? undefined)}
                >
                  <span className="font-mono">..</span>
                </button>
              )}
              {data.directories.length === 0 ? (
                <p className="px-3 py-4 text-sm text-gray-500">
                  {intl.formatMessage(messages.noSubfolders)}
                </p>
              ) : (
                data.directories.map((name) => (
                  <button
                    key={name}
                    type="button"
                    className="flex w-full items-center justify-between space-x-2 border-b border-gray-200 px-3 py-2 text-left text-sm text-gray-800 last:border-b-0 hover:bg-gray-100 dark:border-gray-700 dark:text-gray-200 dark:hover:bg-gray-800"
                    onClick={() =>
                      browse(`${data.path.replace(/\/$/, '')}/${name}`)
                    }
                  >
                    <span className="flex items-center space-x-2 truncate">
                      <FolderIcon className="h-4 w-4 shrink-0 text-indigo-400" />
                      <span className="truncate">{name}</span>
                    </span>
                    <ChevronRightIcon className="h-4 w-4 shrink-0 text-gray-500" />
                  </button>
                ))
              )}
            </>
          )}
        </div>
        {!hostFilesystem && (
        <div className="mt-3 flex items-center space-x-2">
          <input
            type="text"
            className="min-w-0 flex-1"
            placeholder={intl.formatMessage(messages.newFolderPlaceholder)}
            value={newFolderName}
            onChange={(e) => setNewFolderName(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                createFolder();
              }
            }}
          />
          <Button
            buttonType="default"
            disabled={!newFolderName.trim() || isCreating || !data}
            onClick={createFolder}
          >
            <FolderPlusIcon />
            <span>{intl.formatMessage(messages.create)}</span>
          </Button>
        </div>
        )}
      </Modal>
    </Transition>
  );
};

export default FolderBrowser;
