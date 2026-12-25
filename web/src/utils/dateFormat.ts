import type { UISettings } from '@server/interfaces/api/settingsInterfaces';

// Formats a Date per the admin-configured Settings > UI presets (see issue
// #268, modeled on Radarr's/Sonarr's own UI settings tab). These are named
// identifiers rather than raw format tokens, since the project has no
// date-formatting library dependency and only needs a handful of fixed
// presets.

const weekdayShort = (date: Date, locale: string) =>
  date.toLocaleDateString(locale, { weekday: 'short' });
const weekdayLong = (date: Date, locale: string) =>
  date.toLocaleDateString(locale, { weekday: 'long' });
const monthDay = (date: Date) => `${date.getMonth() + 1}/${date.getDate()}`;

export const formatCalendarWeekColumnHeader = (
  date: Date,
  format: UISettings['calendarWeekColumnHeader'],
  locale: string
): string => {
  switch (format) {
    case 'dayFullDate':
      return `${weekdayLong(date, locale)} ${monthDay(date)}`;
    case 'shortDate':
      return monthDay(date);
    case 'dayOnly':
      return `${date.getDate()}`;
    case 'dayDate':
    default:
      return `${weekdayShort(date, locale)} ${monthDay(date)}`;
  }
};

const pad2 = (n: number) => n.toString().padStart(2, '0');

export const formatShortDate = (
  date: Date,
  format: UISettings['shortDateFormat'],
  locale: string
): string => {
  const year = date.getFullYear();
  const month = date.getMonth() + 1;
  const day = date.getDate();
  switch (format) {
    case 'slashUS':
      return `${pad2(month)}/${pad2(day)}/${year}`;
    case 'slashEU':
      return `${pad2(day)}/${pad2(month)}/${year}`;
    case 'iso':
      return `${year}-${pad2(month)}-${pad2(day)}`;
    case 'monthDayYear':
    default:
      return date.toLocaleDateString(locale, {
        month: 'short',
        day: 'numeric',
        year: 'numeric',
      });
  }
};

export const formatLongDate = (
  date: Date,
  format: UISettings['longDateFormat'],
  locale: string
): string => {
  switch (format) {
    case 'dayDateMonthYear':
      return `${weekdayLong(date, locale)} ${date.getDate()} ${date.toLocaleDateString(
        locale,
        { month: 'long' }
      )} ${date.getFullYear()}`;
    case 'dayMonthYear':
    default:
      return date.toLocaleDateString(locale, {
        weekday: 'long',
        month: 'long',
        day: 'numeric',
        year: 'numeric',
      });
  }
};

export const formatTime = (
  date: Date,
  format: UISettings['timeFormat'],
  locale: string
): string =>
  date.toLocaleTimeString(locale, {
    hour: 'numeric',
    minute: '2-digit',
    hour12: format !== '24h',
  });

// Mirrors Radarr's/Sonarr's "1h 15m" vs. "75 minutes" runtime display.
export const formatRuntime = (
  minutes: number,
  format: UISettings['movieRuntimeFormat']
): string => {
  if (format === 'hoursMinutes') {
    const hours = Math.floor(minutes / 60);
    const mins = minutes % 60;
    if (hours === 0) {
      return `${mins}m`;
    }
    return mins === 0 ? `${hours}h` : `${hours}h ${mins}m`;
  }
  return `${minutes} minutes`;
};
