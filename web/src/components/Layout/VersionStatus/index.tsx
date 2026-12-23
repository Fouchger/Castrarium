import Button from '@app/components/Common/Button';
import useToasts from '@app/hooks/useToasts';
import { Permission, useUser } from '@app/hooks/useUser';
import defineMessages from '@app/utils/defineMessages';
import { ArrowUpCircleIcon, ServerIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Layout.VersionStatus', {
  castrarium: 'Castrarium',
  uptodate: 'Up to Date',
  updateavailable: 'Update Available',
  updateconfirm:
    'Pull and apply the update now? Castrarium will restart briefly to finish.',
  updatestarted:
    'Update started — this page may be briefly unreachable while Castrarium restarts.',
  updatefailed: 'Update failed: {error}',
});

interface StatusResponse {
  commitSha: string;
  latestCommitSha?: string;
  updateAvailable: boolean;
}

// New to Castrarium, no upstream Seerr equivalent in behavior: Seerr's own
// VersionStatus (src/components/Layout/VersionStatus) just links to
// Settings > About and leaves applying an update to the user outside the
// app. Ours instead drives the same Settings > Docker "Update All" action
// this app already has, so clicking it both shows and applies the update.
const VersionStatus = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { hasPermission } = useUser();
  const [updating, setUpdating] = useState(false);

  const { data } = useSWR<StatusResponse>('/api/v1/status', {
    refreshInterval: 60 * 1000,
  });

  if (!data || !hasPermission(Permission.ADMIN)) {
    return null;
  }

  const runUpdate = async () => {
    if (!window.confirm(intl.formatMessage(messages.updateconfirm))) {
      return;
    }
    setUpdating(true);
    try {
      await axios.post('/api/v1/settings/containers/update-all');
      addToast(intl.formatMessage(messages.updatestarted), {
        appearance: 'info',
        autoDismiss: true,
      });
    } catch (err) {
      const error = axios.isAxiosError(err)
        ? (err.response?.data as { message?: string } | undefined)?.message ??
          err.message
        : 'Unknown error';
      addToast(intl.formatMessage(messages.updatefailed, { error }), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setUpdating(false);
    }
  };

  return (
    <Button
      buttonType={data.updateAvailable ? 'warning' : 'default'}
      disabled={!data.updateAvailable || updating}
      onClick={runUpdate}
      className="mx-2 flex w-auto items-center !justify-start truncate text-xs"
    >
      <ServerIcon className="h-6 w-6 flex-shrink-0" />
      <span className="ml-2 flex min-w-0 flex-1 flex-col truncate text-left">
        <span className="truncate font-bold">
          {intl.formatMessage(messages.castrarium)}
        </span>
        <span className="truncate">
          {data.updateAvailable
            ? intl.formatMessage(messages.updateavailable)
            : intl.formatMessage(messages.uptodate)}
        </span>
      </span>
      {data.updateAvailable && (
        <ArrowUpCircleIcon className="h-6 w-6 flex-shrink-0" />
      )}
    </Button>
  );
};

export default VersionStatus;
