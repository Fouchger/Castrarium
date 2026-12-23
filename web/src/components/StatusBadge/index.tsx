// Trimmed from upstream: no Plex/Jellyfin deep link, no "open in Radarr/Sonarr"
// link (that integration is out of scope), and no download-progress tooltip
// (there's no Radarr/Sonarr download tracking to show). Keeps the colored
// pill + label upstream shows for each MediaStatus.
import Badge from '@app/components/Common/Badge';
import globalMessages from '@app/i18n/globalMessages';
import { MediaStatus } from '@server/constants/media';
import { useIntl } from 'react-intl';

interface StatusBadgeProps {
  status?: MediaStatus;
  is4k?: boolean;
}

const StatusBadge = ({ status, is4k = false }: StatusBadgeProps) => {
  const intl = useIntl();

  const label = (msg: Parameters<typeof intl.formatMessage>[0]) => {
    const text = intl.formatMessage(msg);
    return is4k ? `4K ${text}` : text;
  };

  switch (status) {
    case MediaStatus.AVAILABLE:
      return (
        <Badge badgeType="success">{label(globalMessages.available)}</Badge>
      );
    case MediaStatus.PARTIALLY_AVAILABLE:
      return (
        <Badge badgeType="success">
          {label(globalMessages.partiallyavailable)}
        </Badge>
      );
    case MediaStatus.PROCESSING:
      return (
        <Badge badgeType="primary">{label(globalMessages.requested)}</Badge>
      );
    case MediaStatus.PENDING:
      return (
        <Badge badgeType="warning">{label(globalMessages.pending)}</Badge>
      );
    case MediaStatus.BLOCKLISTED:
      return (
        <Badge badgeType="danger">{label(globalMessages.blocklisted)}</Badge>
      );
    case MediaStatus.DELETED:
      return (
        <Badge badgeType="danger">{label(globalMessages.deleted)}</Badge>
      );
    default:
      return null;
  }
};

export default StatusBadge;
