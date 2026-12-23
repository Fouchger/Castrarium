import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import {
  ArrowDownTrayIcon,
  ArrowPathIcon,
  PlayIcon,
  StopIcon,
} from '@heroicons/react/24/outline';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.DownloaderControls', {
  up: 'Up',
  stop: 'Stop',
  restart: 'Restart',
  pull: 'Pull Latest Image',
  status: 'Status',
  statusRunning: 'Running',
  statusStopped: 'Stopped',
  statusNotCreated: 'Not Created',
  statusError: 'Error',
  actionFailed: 'Action failed: {error}',
});

export interface ContainerStatus {
  exists: boolean;
  running: boolean;
  status?: string;
  health?: string;
  error?: string;
}

type Action = 'up' | 'stop' | 'restart' | 'pull';

interface DownloaderControlsProps {
  // "gluetun" or "qbittorrent" — matches the service name in the
  // /api/v1/settings/{service}/{status,up,stop,restart,pull} routes
  // (see internal/dockerctl.Service).
  service: 'gluetun' | 'qbittorrent';
}

const DownloaderControls = ({ service }: DownloaderControlsProps) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const [pendingAction, setPendingAction] = useState<Action | null>(null);

  const { data: status, mutate } = useSWR<ContainerStatus>(
    `/api/v1/settings/${service}/status`,
    { refreshInterval: 10000 }
  );

  const runAction = async (action: Action) => {
    setPendingAction(action);
    try {
      await axios.post(`/api/v1/settings/${service}/${action}`);
      await mutate();
    } catch (err) {
      const error = axios.isAxiosError(err)
        ? (err.response?.data as { message?: string } | undefined)?.message ??
          err.message
        : 'Unknown error';
      addToast(intl.formatMessage(messages.actionFailed, { error }), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setPendingAction(null);
    }
  };

  const badge = (() => {
    if (!status) {
      return <Badge badgeType="warning">…</Badge>;
    }
    if (status.error) {
      return (
        <Badge badgeType="danger">{intl.formatMessage(messages.statusError)}</Badge>
      );
    }
    if (!status.exists) {
      return (
        <Badge badgeType="warning">
          {intl.formatMessage(messages.statusNotCreated)}
        </Badge>
      );
    }
    return status.running ? (
      <Badge badgeType="success">{intl.formatMessage(messages.statusRunning)}</Badge>
    ) : (
      <Badge badgeType="warning">{intl.formatMessage(messages.statusStopped)}</Badge>
    );
  })();

  const isBusy = pendingAction !== null;

  return (
    <div className="mb-6 rounded-lg bg-gray-800 p-4">
      <div className="mb-3 flex items-center justify-between">
        <h4 className="text-lg font-medium">{intl.formatMessage(messages.status)}</h4>
        {badge}
      </div>
      <div className="flex flex-wrap gap-2">
        <Button
          buttonType="success"
          disabled={isBusy}
          onClick={() => runAction('up')}
        >
          <PlayIcon />
          <span>{intl.formatMessage(messages.up)}</span>
        </Button>
        <Button buttonType="danger" disabled={isBusy} onClick={() => runAction('stop')}>
          <StopIcon />
          <span>{intl.formatMessage(messages.stop)}</span>
        </Button>
        <Button
          buttonType="warning"
          disabled={isBusy}
          onClick={() => runAction('restart')}
        >
          <ArrowPathIcon />
          <span>{intl.formatMessage(messages.restart)}</span>
        </Button>
        <Button
          buttonType="default"
          disabled={isBusy}
          onClick={() => runAction('pull')}
        >
          <ArrowDownTrayIcon />
          <span>{intl.formatMessage(messages.pull)}</span>
        </Button>
      </div>
    </div>
  );
};

export default DownloaderControls;
