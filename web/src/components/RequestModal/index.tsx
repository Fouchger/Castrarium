// Trimmed from upstream: a single confirm dialog that creates a request in
// our own database and reports back the new status. The full AdvancedRequester
// (Radarr/Sonarr server & quality-profile targeting) and per-user quota
// display are follow-up work — they only matter once download automation is
// wired up, which this rewrite doesn't have yet.
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownTrayIcon, XMarkIcon } from '@heroicons/react/24/solid';
import { MediaStatus } from '@server/constants/media';
import axios from 'axios';
import { useEffect, useState } from 'react';
import { useIntl } from 'react-intl';

interface MovieDetails {
  title: string;
  posterPath?: string;
}
interface TvDetails {
  name: string;
  posterPath?: string;
  seasons: { seasonNumber: number; name: string; episodeCount: number }[];
}

interface RequestModalProps {
  show: boolean;
  type: 'movie' | 'tv' | 'collection';
  tmdbId: number;
  onComplete?: (newStatus: MediaStatus) => void;
  onCancel?: () => void;
  onUpdating?: (isUpdating: boolean) => void;
}

const messages = defineMessages('components.RequestModal', {
  requestmovie: 'Request Movie',
  requesttv: 'Request Series',
  requestseasons: 'Select the seasons you would like to request.',
  allseasons: 'All Seasons',
});

const RequestModal = ({
  show,
  type,
  tmdbId,
  onComplete,
  onCancel,
  onUpdating,
}: RequestModalProps) => {
  const intl = useIntl();
  const [movie, setMovie] = useState<MovieDetails | null>(null);
  const [tv, setTv] = useState<TvDetails | null>(null);
  const [selectedSeasons, setSelectedSeasons] = useState<number[]>([]);
  const [isSubmitting, setIsSubmitting] = useState(false);

  useEffect(() => {
    if (!show || type === 'collection') {
      return;
    }
    if (type === 'movie') {
      axios.get<MovieDetails>(`/api/v1/movie/${tmdbId}`).then((r) => setMovie(r.data));
    } else {
      axios.get<TvDetails>(`/api/v1/tv/${tmdbId}`).then((r) => {
        setTv(r.data);
        setSelectedSeasons(
          r.data.seasons.filter((s) => s.seasonNumber > 0).map((s) => s.seasonNumber)
        );
      });
    }
  }, [show, type, tmdbId]);

  if (!show) {
    return null;
  }

  const title = type === 'movie' ? movie?.title : tv?.name;

  const submit = async () => {
    setIsSubmitting(true);
    onUpdating?.(true);
    try {
      await axios.post('/api/v1/request', {
        mediaType: type,
        mediaId: tmdbId,
        seasons: type === 'tv' ? selectedSeasons : undefined,
      });
      onComplete?.(MediaStatus.PENDING);
    } finally {
      setIsSubmitting(false);
      onUpdating?.(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-gray-900/80 p-4">
      <div className="w-full max-w-md rounded-lg bg-gray-800 shadow-xl ring-1 ring-gray-700">
        <div className="flex items-center justify-between border-b border-gray-700 px-4 py-3">
          <h3 className="text-lg font-medium text-white">
            {title ??
              intl.formatMessage(
                type === 'movie' ? messages.requestmovie : messages.requesttv
              )}
          </h3>
          <button onClick={() => onCancel?.()} className="text-gray-400 hover:text-white">
            <XMarkIcon className="h-5 w-5" />
          </button>
        </div>
        <div className="px-4 py-4">
          {type === 'tv' && !tv ? (
            <LoadingSpinner />
          ) : type === 'tv' && tv ? (
            <div>
              <p className="mb-2 text-sm text-gray-300">
                {intl.formatMessage(messages.requestseasons)}
              </p>
              <div className="max-h-48 space-y-1 overflow-y-auto">
                {tv.seasons
                  .filter((s) => s.seasonNumber > 0)
                  .map((s) => (
                    <label
                      key={s.seasonNumber}
                      className="flex items-center space-x-2 text-sm text-gray-200"
                    >
                      <input
                        type="checkbox"
                        checked={selectedSeasons.includes(s.seasonNumber)}
                        onChange={(e) =>
                          setSelectedSeasons((prev) =>
                            e.target.checked
                              ? [...prev, s.seasonNumber]
                              : prev.filter((n) => n !== s.seasonNumber)
                          )
                        }
                      />
                      <span>{s.name}</span>
                    </label>
                  ))}
              </div>
            </div>
          ) : (
            <p className="text-sm text-gray-300">
              {intl.formatMessage(messages.requestmovie)}?
            </p>
          )}
        </div>
        <div className="flex justify-end space-x-2 border-t border-gray-700 px-4 py-3">
          <Button buttonType="default" onClick={() => onCancel?.()}>
            {intl.formatMessage(globalMessages.cancel)}
          </Button>
          <Button
            buttonType="primary"
            disabled={isSubmitting || (type === 'tv' && selectedSeasons.length === 0)}
            onClick={submit}
          >
            <ArrowDownTrayIcon />
            <span>{intl.formatMessage(globalMessages.request)}</span>
          </Button>
        </div>
      </div>
    </div>
  );
};

export default RequestModal;
