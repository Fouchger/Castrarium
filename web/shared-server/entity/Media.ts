// Minimal shim of upstream's Media entity: just the JSON shape our Go
// backend returns as `mediaInfo` on discover results, not a TypeORM entity.
import type { MediaRequestStatus, MediaStatus } from '@server/constants/media';

interface DownloadingItem {
  size: number;
  sizeLeft: number;
  status: string;
  timeLeft: string;
  estimatedCompletionTime: Date;
  title: string;
}

interface Media {
  id: number;
  mediaType: 'movie' | 'tv';
  tmdbId: number;
  status: MediaStatus;
  status4k: MediaStatus;
  requests?: { id: number; status: MediaRequestStatus }[];
  downloadStatus?: DownloadingItem[];
  downloadStatus4k?: DownloadingItem[];
  hasActiveRequest?: boolean;
  watchlists?: unknown[];
}

export default Media;
