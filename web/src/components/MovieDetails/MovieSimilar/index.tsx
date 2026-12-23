import Header from '@app/components/Common/Header';
import ListView from '@app/components/Common/ListView';
import PageTitle from '@app/components/Common/PageTitle';
import useDiscover from '@app/hooks/useDiscover';
import defineMessages from '@app/utils/defineMessages';
import type { MovieResult } from '@server/models/Search';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.MovieDetails', {
  similar: 'Similar Titles',
});

interface MovieDetailsType {
  id: number;
  title: string;
}

const MovieSimilar = () => {
  const intl = useIntl();
  const router = useRouter();
  const { data: movieData } = useSWR<MovieDetailsType>(
    router.query.movieId ? `/api/v1/movie/${router.query.movieId}` : null
  );
  const { isLoadingInitialData, isEmpty, isLoadingMore, isReachingEnd, titles, fetchMore } =
    useDiscover<MovieResult>(`/api/v1/movie/${router.query.movieId}/similar`);

  return (
    <>
      <PageTitle title={[intl.formatMessage(messages.similar), movieData?.title]} />
      <div className="mb-5 mt-1">
        <Header
          subtext={
            <Link href={`/movie/${movieData?.id}`} className="hover:underline">
              {movieData?.title}
            </Link>
          }
        >
          {intl.formatMessage(messages.similar)}
        </Header>
      </div>
      <ListView
        items={titles}
        isEmpty={isEmpty}
        isReachingEnd={isReachingEnd}
        isLoading={
          isLoadingInitialData || (isLoadingMore && (titles?.length ?? 0) > 0)
        }
        onScrollBottom={fetchMore}
      />
    </>
  );
};

export default MovieSimilar;
