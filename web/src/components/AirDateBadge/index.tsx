import Badge from '@app/components/Common/Badge';
import { SettingsContext } from '@app/context/SettingsContext';
import defineMessages from '@app/utils/defineMessages';
import { useContext } from 'react';
import { FormattedRelativeTime, useIntl } from 'react-intl';

const messages = defineMessages('components.AirDateBadge', {
  airedrelative: 'Aired {relativeTime}',
  airsrelative: 'Airing {relativeTime}',
});

type AirDateBadgeProps = {
  airDate: string;
};

const AirDateBadge = ({ airDate }: AirDateBadgeProps) => {
  const DAY_MS = 1000 * 60 * 60 * 24;
  const RELATIVE_WINDOW_MS = DAY_MS * 8;
  const intl = useIntl();
  const { currentSettings } = useContext(SettingsContext);
  // TMDB air_date has no time/tz, it's just the origin country's local date.
  // We pin it to UTC anyway for consistency.
  const dAirDate = new Date(airDate);
  dAirDate.setUTCHours(0, 0, 0, 0);
  const todayUtc = new Date();
  todayUtc.setUTCHours(0, 0, 0, 0);
  const diffMs = dAirDate.getTime() - todayUtc.getTime();
  const alreadyAired = diffMs < 0;
  // Settings > UI's "Show Relative Dates" (see issue #268) gates this badge,
  // mirroring Radarr's/Sonarr's own setting of the same name.
  const showRelative =
    currentSettings.uiSettings.showRelativeDates &&
    Math.abs(diffMs) <= RELATIVE_WINDOW_MS;
  const diffInDays = diffMs / DAY_MS;

  return (
    <div className="flex items-center space-x-2">
      <Badge badgeType="light">
        {intl.formatDate(dAirDate, {
          year: 'numeric',
          month: 'long',
          day: 'numeric',
          timeZone: 'UTC',
        })}
      </Badge>
      {showRelative && (
        <Badge badgeType="light">
          {intl.formatMessage(
            alreadyAired ? messages.airedrelative : messages.airsrelative,
            {
              relativeTime: (
                <FormattedRelativeTime
                  value={diffInDays}
                  unit="day"
                  numeric="auto"
                />
              ),
            }
          )}
        </Badge>
      )}
    </div>
  );
};

export default AirDateBadge;
