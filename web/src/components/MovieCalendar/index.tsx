import Button from '@app/components/Common/Button';
import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import { SettingsContext } from '@app/context/SettingsContext';
import defineMessages from '@app/utils/defineMessages';
import { ChevronLeftIcon, ChevronRightIcon } from '@heroicons/react/24/solid';
import { useContext, useMemo, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

// A month grid of monitored library movies' TMDB release dates
// (theatrical/digital/physical) plus monitored series' episode air dates —
// the same event kinds Radarr's and Sonarr's own Calendars show, merged
// onto one grid here since Castrarium merges both libraries into a single
// UI. Backed by internal/httpapi.handleGetCalendar.
const messages = defineMessages('components.MovieCalendar', {
  calendar: 'Calendar',
  today: 'Today',
  theatrical: 'Cinemas',
  digital: 'Digital',
  physical: 'Physical',
  episode: 'Episode',
});

interface CalendarEvent {
  movieId?: number;
  episodeId?: number;
  title: string;
  type: 'theatrical' | 'digital' | 'physical' | 'episode';
  date: string;
  hasFile: boolean;
}

const typeColor: Record<CalendarEvent['type'], string> = {
  theatrical: 'border-purple-500',
  digital: 'border-indigo-500',
  physical: 'border-blue-500',
  episode: 'border-teal-500',
};

// Formats a local Date as the plain YYYY-MM-DD the backend sends, without
// going through UTC the way toISOString() does (#292).
const toDateKey = (date: Date) =>
  `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(
    date.getDate()
  ).padStart(2, '0')}`;

const MovieCalendar = () => {
  const intl = useIntl();
  const { currentSettings } = useContext(SettingsContext);
  const { data: events } = useSWR<CalendarEvent[]>('/api/v1/calendar');
  const [cursor, setCursor] = useState(() => {
    const now = new Date();
    return new Date(now.getFullYear(), now.getMonth(), 1);
  });

  // Settings > UI's Calendar section (see issue #268, modeled on Radarr's/
  // Sonarr's own UI settings tab): First Day of Week shifts which column
  // Sunday/Monday starts in; Week Column Header controls the header row's
  // weekday label. Upstream's own setting also carries a per-day date
  // (e.g. "Tue 3/25"), which only makes sense in their week-view calendar —
  // this one is a month grid, where every row is a different week, so only
  // the weekday-name part applies here.
  const firstDayOfWeek =
    currentSettings.uiSettings.calendarFirstDayOfWeek === 'monday' ? 1 : 0;
  const useFullWeekdayNames =
    currentSettings.uiSettings.calendarWeekColumnHeader === 'dayFullDate';

  const weekdayLabels = useMemo(() => {
    // 2023-01-01 was a Sunday; any known Sunday works as the base to walk
    // forward from so the labels line up with firstDayOfWeek regardless of
    // the current month being rendered.
    const sunday = new Date(2023, 0, 1);
    return Array.from({ length: 7 }, (_, i) => {
      const d = new Date(sunday);
      d.setDate(sunday.getDate() + ((firstDayOfWeek + i) % 7));
      return d.toLocaleDateString(intl.locale, {
        weekday: useFullWeekdayNames ? 'long' : 'short',
      });
    });
  }, [firstDayOfWeek, useFullWeekdayNames, intl.locale]);

  const eventsByDate = useMemo(() => {
    const map = new Map<string, CalendarEvent[]>();
    (events ?? []).forEach((e) => {
      const list = map.get(e.date) ?? [];
      list.push(e);
      map.set(e.date, list);
    });
    return map;
  }, [events]);

  const days = useMemo(() => {
    const year = cursor.getFullYear();
    const month = cursor.getMonth();
    const firstOfMonth = new Date(year, month, 1);
    const start = new Date(firstOfMonth);
    const diff = (firstOfMonth.getDay() - firstDayOfWeek + 7) % 7;
    start.setDate(start.getDate() - diff);
    const out: Date[] = [];
    for (let i = 0; i < 42; i += 1) {
      const d = new Date(start);
      d.setDate(start.getDate() + i);
      out.push(d);
    }
    return out;
  }, [cursor, firstDayOfWeek]);

  const title = intl.formatMessage(messages.calendar);
  const monthLabel = cursor.toLocaleDateString(intl.locale, {
    month: 'long',
    year: 'numeric',
  });

  return (
    <>
      <PageTitle title={title} />
      <div className="mb-4 flex items-center justify-between">
        <Header>{title}</Header>
        <div className="flex items-center gap-2">
          <Button
            buttonType="ghost"
            buttonSize="sm"
            onClick={() =>
              setCursor(new Date(cursor.getFullYear(), cursor.getMonth() - 1, 1))
            }
          >
            <ChevronLeftIcon className="h-4 w-4" />
          </Button>
          <span className="w-40 text-center text-gray-700 dark:text-gray-200">{monthLabel}</span>
          <Button
            buttonType="ghost"
            buttonSize="sm"
            onClick={() =>
              setCursor(new Date(cursor.getFullYear(), cursor.getMonth() + 1, 1))
            }
          >
            <ChevronRightIcon className="h-4 w-4" />
          </Button>
          <Button
            buttonType="ghost"
            buttonSize="sm"
            onClick={() => {
              const now = new Date();
              setCursor(new Date(now.getFullYear(), now.getMonth(), 1));
            }}
          >
            {intl.formatMessage(messages.today)}
          </Button>
        </div>
      </div>

      <div className="grid grid-cols-7 gap-px overflow-hidden rounded-t-md bg-gray-300 dark:bg-gray-700">
        {weekdayLabels.map((label) => (
          <div
            key={label}
            className="bg-gray-100 py-1 text-center text-xs font-medium text-gray-600 dark:bg-gray-800 dark:text-gray-300"
          >
            {label}
          </div>
        ))}
      </div>

      {!events ? (
        <LoadingSpinner />
      ) : (
        <div className="grid grid-cols-7 gap-px overflow-hidden rounded-b-md bg-gray-300 dark:bg-gray-700">
          {days.map((day) => {
            // `day` is local midnight; toISOString() converts to UTC
            // first, which rolls back to the previous day for any
            // positive UTC offset and shows every event a day late east
            // of UTC (#292). Build the key from the local date parts
            // instead, matching the plain YYYY-MM-DD the backend sends.
            const key = toDateKey(day);
            const dayEvents = eventsByDate.get(key) ?? [];
            const inMonth = day.getMonth() === cursor.getMonth();
            return (
              <div
                key={key}
                className={`min-h-[6rem] bg-white p-1 dark:bg-gray-900 ${
                  inMonth ? '' : 'opacity-40'
                }`}
              >
                <div className="text-xs text-gray-600 dark:text-gray-400">{day.getDate()}</div>
                <div className="mt-1 space-y-1">
                  {dayEvents.map((e) => (
                    <div
                      key={`${e.type}-${e.movieId ?? e.episodeId}`}
                      className={`truncate border-l-2 bg-gray-100 px-1 py-0.5 text-xs text-gray-900 dark:bg-gray-800 dark:text-gray-100 ${typeColor[e.type]}`}
                      title={`${e.title} — ${intl.formatMessage(messages[e.type])}`}
                    >
                      {e.title}
                    </div>
                  ))}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </>
  );
};

export default MovieCalendar;
