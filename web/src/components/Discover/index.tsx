// Trimmed from upstream: the sliders shown are a fixed default set, in the
// same order Seerr ships by default. The admin "Customize Discover" editor
// (drag-reorder, add/remove sliders, a DiscoverSlider database table) is
// follow-up work. PlexWatchlistSlider is left out for now — it depends on
// syncing the user's personal Plex Watchlist (a separate plex.tv API, not
// the library scan that now backs RecentlyAddedSlider).
import PageTitle from '@app/components/Common/PageTitle';
import MovieGenreSlider from '@app/components/Discover/MovieGenreSlider';
import NetworkSlider from '@app/components/Discover/NetworkSlider';
import RecentRequestsSlider from '@app/components/Discover/RecentRequestsSlider';
import RecentlyAddedSlider from '@app/components/Discover/RecentlyAddedSlider';
import StudioSlider from '@app/components/Discover/StudioSlider';
import TvGenreSlider from '@app/components/Discover/TvGenreSlider';
import { sliderTitles } from '@app/components/Discover/constants';
import MediaSlider from '@app/components/MediaSlider';
import defineMessages from '@app/utils/defineMessages';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Discover', {
  discover: 'Discover',
});

const Discover = () => {
  const intl = useIntl();

  const now = new Date();
  const offset = now.getTimezoneOffset();
  const upcomingDate = new Date(now.getTime() - offset * 60 * 1000)
    .toISOString()
    .split('T')[0];

  return (
    <>
      <PageTitle title={intl.formatMessage(messages.discover)} />
      <RecentlyAddedSlider />
      <RecentRequestsSlider />
      <MediaSlider
        sliderKey="trending"
        title={intl.formatMessage(sliderTitles.trending)}
        url="/api/v1/discover/trending"
        linkUrl="/discover/trending"
      />
      <MediaSlider
        sliderKey="popular-movies"
        title={intl.formatMessage(sliderTitles.popularmovies)}
        url="/api/v1/discover/movies"
        linkUrl="/discover/movies"
      />
      <MovieGenreSlider />
      <MediaSlider
        sliderKey="upcoming"
        title={intl.formatMessage(sliderTitles.upcoming)}
        linkUrl={`/discover/movies?primaryReleaseDateGte=${upcomingDate}`}
        url="/api/v1/discover/movies"
        extraParams={`primaryReleaseDateGte=${upcomingDate}`}
      />
      <StudioSlider />
      <MediaSlider
        sliderKey="popular-tv"
        title={intl.formatMessage(sliderTitles.populartv)}
        url="/api/v1/discover/tv"
        linkUrl="/discover/tv"
      />
      <TvGenreSlider />
      <MediaSlider
        sliderKey="upcoming-tv"
        title={intl.formatMessage(sliderTitles.upcomingtv)}
        linkUrl={`/discover/tv?firstAirDateGte=${upcomingDate}`}
        url="/api/v1/discover/tv"
        extraParams={`firstAirDateGte=${upcomingDate}`}
      />
      <NetworkSlider />
    </>
  );
};

export default Discover;
