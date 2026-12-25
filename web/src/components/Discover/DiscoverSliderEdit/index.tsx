// Trimmed from upstream: reordering is via the up/down arrow buttons only
// (upstream also supports react-aria drag-and-drop, a dependency this
// rewrite doesn't have).
import Button from '@app/components/Common/Button';
import SlideCheckbox from '@app/components/Common/SlideCheckbox';
import Tooltip from '@app/components/Common/Tooltip';
import CreateSlider from '@app/components/Discover/CreateSlider';
import {
  DiscoverSliderType,
  sliderTitles,
  type DiscoverSlider,
} from '@app/components/Discover/constants';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import {
  ArrowUturnLeftIcon,
  Bars3Icon,
  ChevronDownIcon,
  ChevronUpIcon,
  PencilIcon,
  XMarkIcon,
} from '@heroicons/react/24/solid';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Discover.DiscoverSliderEdit', {
  deletesuccess: 'Sucessfully deleted slider.',
  deletefail: 'Failed to delete slider.',
  remove: 'Remove',
  enable: 'Toggle Visibility',
});

export const Position = {
  Above: 'Above',
  Below: 'Below',
} as const;

type DiscoverSliderEditProps = {
  slider: Partial<DiscoverSlider>;
  onEnable: () => void;
  onDelete: () => void;
  onPositionUpdate: (
    updatedItemId: number,
    position: keyof typeof Position
  ) => void;
  children: React.ReactNode;
  disableUpButton: boolean;
  disableDownButton: boolean;
};

const sliderTitleKey: Partial<Record<DiscoverSliderType, keyof typeof sliderTitles>> = {
  [DiscoverSliderType.RECENTLY_ADDED]: 'recentlyAdded',
  [DiscoverSliderType.RECENT_REQUESTS]: 'recentrequests',
  [DiscoverSliderType.PLEX_WATCHLIST]: 'plexwatchlist',
  [DiscoverSliderType.TRENDING]: 'trending',
  [DiscoverSliderType.POPULAR_MOVIES]: 'popularmovies',
  [DiscoverSliderType.MOVIE_GENRES]: 'moviegenres',
  [DiscoverSliderType.UPCOMING_MOVIES]: 'upcoming',
  [DiscoverSliderType.STUDIOS]: 'studios',
  [DiscoverSliderType.POPULAR_TV]: 'populartv',
  [DiscoverSliderType.TV_GENRES]: 'tvgenres',
  [DiscoverSliderType.UPCOMING_TV]: 'upcomingtv',
  [DiscoverSliderType.NETWORKS]: 'networks',
  [DiscoverSliderType.TMDB_MOVIE_KEYWORD]: 'tmdbmoviekeyword',
  [DiscoverSliderType.TMDB_TV_KEYWORD]: 'tmdbtvkeyword',
  [DiscoverSliderType.TMDB_MOVIE_GENRE]: 'tmdbmoviegenre',
  [DiscoverSliderType.TMDB_TV_GENRE]: 'tmdbtvgenre',
  [DiscoverSliderType.TMDB_STUDIO]: 'tmdbstudio',
  [DiscoverSliderType.TMDB_NETWORK]: 'tmdbnetwork',
  [DiscoverSliderType.TMDB_SEARCH]: 'tmdbsearch',
  [DiscoverSliderType.TMDB_MOVIE_STREAMING_SERVICES]:
    'tmdbmoviestreamingservices',
  [DiscoverSliderType.TMDB_TV_STREAMING_SERVICES]: 'tmdbtvstreamingservices',
};

const DiscoverSliderEdit = ({
  slider,
  children,
  onEnable,
  onDelete,
  onPositionUpdate,
  disableUpButton,
  disableDownButton,
}: DiscoverSliderEditProps) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const [isEditing, setIsEditing] = useState(false);

  const deleteSlider = async () => {
    try {
      await axios.delete(`/api/v1/settings/discover/${slider.id}`);
      addToast(intl.formatMessage(messages.deletesuccess), {
        appearance: 'success',
        autoDismiss: true,
      });
      onDelete();
    } catch {
      addToast(intl.formatMessage(messages.deletefail), {
        appearance: 'error',
        autoDismiss: true,
      });
    }
  };

  const getSliderTitle = (slider: Partial<DiscoverSlider>): string => {
    const key = slider.type !== undefined ? sliderTitleKey[slider.type] : undefined;
    return key ? intl.formatMessage(sliderTitles[key]) : 'Unknown Slider';
  };

  return (
    <div
      data-testid="discover-slider-edit-mode"
      className="relative mb-4 rounded-lg bg-gray-100 shadow-md dark:bg-gray-800"
    >
      <div className="flex w-full flex-col rounded-t-lg border-l border-r border-t border-gray-200 bg-gray-200 p-4 text-gray-600 dark:border-gray-800 dark:bg-gray-900 dark:text-gray-400 md:flex-row md:items-center md:space-x-2">
        <div className="mb-4 flex space-x-2 md:mb-0">
          <Bars3Icon className="h-6 w-6" />
          <div className="w-7/12 truncate md:w-full">
            {getSliderTitle(slider)}
            {slider.title && !slider.isBuiltIn && (
              <span className="ml-2 text-sm text-gray-500">
                ({slider.title})
              </span>
            )}
          </div>
        </div>
        <div className="flex items-center space-x-2">
          {!slider.isBuiltIn && (
            <>
              {!isEditing ? (
                <Button
                  buttonType="warning"
                  buttonSize="sm"
                  onClick={() => setIsEditing(true)}
                >
                  <PencilIcon />
                  <span>{intl.formatMessage(globalMessages.edit)}</span>
                </Button>
              ) : (
                <Button
                  buttonType="default"
                  buttonSize="sm"
                  onClick={() => setIsEditing(false)}
                >
                  <ArrowUturnLeftIcon />
                  <span>{intl.formatMessage(globalMessages.cancel)}</span>
                </Button>
              )}
              <Button
                data-testid="discover-slider-remove-button"
                buttonType="danger"
                buttonSize="sm"
                onClick={() => deleteSlider()}
              >
                <XMarkIcon />
                <span>{intl.formatMessage(messages.remove)}</span>
              </Button>
            </>
          )}
          <div className="flex px-2">
            <button
              className="text-gray-700 hover:text-gray-900 disabled:text-gray-300 dark:text-gray-400 dark:hover:text-white dark:disabled:text-gray-800"
              onClick={() => onPositionUpdate(Number(slider.id), Position.Above)}
              disabled={disableUpButton}
            >
              <ChevronUpIcon className="h-7 w-7 md:h-6 md:w-6" />
            </button>
            <button
              className="text-gray-700 hover:text-gray-900 disabled:text-gray-300 dark:text-gray-400 dark:hover:text-white dark:disabled:text-gray-800"
              onClick={() => onPositionUpdate(Number(slider.id), Position.Below)}
              disabled={disableDownButton}
            >
              <ChevronDownIcon className="h-7 w-7 md:h-6 md:w-6" />
            </button>
          </div>
          <div className="text-right">
            <Tooltip content={intl.formatMessage(messages.enable)}>
              <div>
                <SlideCheckbox onClick={() => onEnable()} checked={slider.enabled} />
              </div>
            </Tooltip>
          </div>
        </div>
      </div>
      {isEditing ? (
        <div className="p-4">
          <CreateSlider
            onCreate={() => {
              onDelete();
              setIsEditing(false);
            }}
            slider={slider}
          />
        </div>
      ) : (
        <div className={`-mt-6 p-4 ${!slider.enabled ? 'opacity-50' : ''}`}>
          {children}
        </div>
      )}
    </div>
  );
};

export default DiscoverSliderEdit;
