import Button from '@app/components/Common/Button';
import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import defineMessages from '@app/utils/defineMessages';
import { ChevronLeftIcon, ChevronRightIcon } from '@heroicons/react/24/solid';
import { useMemo, useState } from 'react';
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

const MovieCalendar = () => {
  const intl = useIntl();
  const { data: events } = useSWR<CalendarEvent[]>('/api/v1/calendar');
  const [cursor, setCursor] = useState(() => {
    const now = new Date();
    return new Date(now.getFullYear(), now.getMonth(), 1);
  });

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
    start.setDate(start.getDate() - start.getDay());
    const out: Date[] = [];
    for (let i = 0; i < 42; i += 1) {
      const d = new Date(start);
      d.setDate(start.getDate() + i);
      out.push(d);
    }
    return out;
  }, [cursor]);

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
          <span className="w-40 text-center text-gray-200">{monthLabel}</span>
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

      {!events ? (
        <LoadingSpinner />
      ) : (
        <div className="grid grid-cols-7 gap-px overflow-hidden rounded-md bg-gray-700">
          {days.map((day) => {
            const key = day.toISOString().slice(0, 10);
            const dayEvents = eventsByDate.get(key) ?? [];
            const inMonth = day.getMonth() === cursor.getMonth();
            return (
              <div
                key={key}
                className={`min-h-[6rem] bg-gray-900 p-1 ${
                  inMonth ? '' : 'opacity-40'
                }`}
              >
                <div className="text-xs text-gray-400">{day.getDate()}</div>
                <div className="mt-1 space-y-1">
                  {dayEvents.map((e) => (
                    <div
                      key={`${e.type}-${e.movieId ?? e.episodeId}`}
                      className={`truncate border-l-2 bg-gray-800 px-1 py-0.5 text-xs text-gray-100 ${typeColor[e.type]}`}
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
