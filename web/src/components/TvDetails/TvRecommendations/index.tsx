import Header from '@app/components/Common/Header';
import ListView from '@app/components/Common/ListView';
import PageTitle from '@app/components/Common/PageTitle';
import useDiscover from '@app/hooks/useDiscover';
import defineMessages from '@app/utils/defineMessages';
import type { TvResult } from '@server/models/Search';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.TvDetails', {
  recommendations: 'Recommendations',
});

interface TvDetailsType {
  id: number;
  name: string;
}

const TvRecommendations = () => {
  const intl = useIntl();
  const router = useRouter();
  const { data: tvData } = useSWR<TvDetailsType>(
    router.query.tvId ? `/api/v1/tv/${router.query.tvId}` : null
  );
  const { isLoadingInitialData, isEmpty, isLoadingMore, isReachingEnd, titles, fetchMore } =
    useDiscover<TvResult>(`/api/v1/tv/${router.query.tvId}/recommendations`);

  return (
    <>
      <PageTitle title={[intl.formatMessage(messages.recommendations), tvData?.name]} />
      <div className="mb-5 mt-1">
        <Header
          subtext={
            <Link href={`/tv/${tvData?.id}`} className="hover:underline">
              {tvData?.name}
            </Link>
          }
        >
          {intl.formatMessage(messages.recommendations)}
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

export default TvRecommendations;
