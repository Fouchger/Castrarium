import Header from '@app/components/Common/Header';
import ErrorPage from '@app/components/Common/ErrorPage';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import PersonCard from '@app/components/PersonCard';
import defineMessages from '@app/utils/defineMessages';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.MovieDetails.MovieCast', {
  fullcast: 'Full Cast',
});

interface MovieDetailsType {
  id: number;
  title: string;
  credits: {
    cast: { id: number; name: string; character: string; profilePath?: string }[];
  };
}

const MovieCast = () => {
  const router = useRouter();
  const intl = useIntl();
  const { data, error } = useSWR<MovieDetailsType>(
    router.query.movieId ? `/api/v1/movie/${router.query.movieId}` : null
  );

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  if (!data) {
    return <ErrorPage statusCode={404} />;
  }

  return (
    <>
      <PageTitle title={[intl.formatMessage(messages.fullcast), data.title]} />
      <div className="mb-5 mt-1">
        <Header
          subtext={
            <Link href={`/movie/${data.id}`} className="hover:underline">
              {data.title}
            </Link>
          }
        >
          {intl.formatMessage(messages.fullcast)}
        </Header>
      </div>
      <ul className="cards-vertical">
        {data.credits.cast.map((person, index) => (
          <li key={`cast-${person.id}-${index}`}>
            <PersonCard
              name={person.name}
              personId={person.id}
              subName={person.character}
              profilePath={person.profilePath}
              canExpand
            />
          </li>
        ))}
      </ul>
    </>
  );
};

export default MovieCast;
