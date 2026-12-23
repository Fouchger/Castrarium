// Trimmed from upstream: no mutateParent prop (the watchlist slider refetches
// via mutate('/api/v1/discover/watchlist') instead of a direct parent callback).
import TitleCard from '@app/components/TitleCard';
import { Permission, useUser } from '@app/hooks/useUser';
import type Media from '@server/entity/Media';
import { useInView } from 'react-intersection-observer';
import useSWR from 'swr';

export interface TmdbTitleCardProps {
  id: number;
  tmdbId: number;
  type: 'movie' | 'tv';
  canExpand?: boolean;
  isAddedToWatchlist?: boolean;
}

interface MovieDetails {
  id: number;
  title: string;
  overview: string;
  posterPath?: string;
  releaseDate?: string;
  mediaInfo?: Media;
  onUserWatchlist?: boolean;
}

interface TvDetails {
  id: number;
  name: string;
  overview: string;
  posterPath?: string;
  firstAirDate?: string;
  mediaInfo?: Media;
  onUserWatchlist?: boolean;
}

const isMovie = (movie: MovieDetails | TvDetails): movie is MovieDetails => {
  return (movie as MovieDetails).title !== undefined;
};

const TmdbTitleCard = ({
  id,
  tmdbId,
  type,
  canExpand,
  isAddedToWatchlist,
}: TmdbTitleCardProps) => {
  const { hasPermission } = useUser();

  const { ref, inView } = useInView({
    triggerOnce: true,
  });
  const url =
    type === 'movie' ? `/api/v1/movie/${tmdbId}` : `/api/v1/tv/${tmdbId}`;
  const { data: title, error } = useSWR<MovieDetails | TvDetails>(
    inView ? url : null
  );

  if (!title && !error) {
    return (
      <div ref={ref}>
        <TitleCard.Placeholder canExpand={canExpand} />
      </div>
    );
  }

  if (!title) {
    return hasPermission(Permission.ADMIN) ? (
      <TitleCard.ErrorCard id={id} tmdbId={tmdbId} type={type} />
    ) : null;
  }

  return isMovie(title) ? (
    <TitleCard
      key={title.id}
      id={title.id}
      image={title.posterPath}
      status={title.mediaInfo?.status}
      summary={title.overview}
      title={title.title}
      year={title.releaseDate}
      mediaType="movie"
      canExpand={canExpand}
      isAddedToWatchlist={isAddedToWatchlist ?? title.onUserWatchlist}
    />
  ) : (
    <TitleCard
      key={title.id}
      id={title.id}
      image={title.posterPath}
      status={title.mediaInfo?.status}
      summary={title.overview}
      title={title.name}
      year={title.firstAirDate}
      mediaType="tv"
      canExpand={canExpand}
      isAddedToWatchlist={isAddedToWatchlist ?? title.onUserWatchlist}
    />
  );
};

export default TmdbTitleCard;
