// Trimmed from upstream: no AsyncSelect/autocomplete pickers for
// keywords/genres/studios/networks (they need TMDB search endpoints and
// selector components this rewrite doesn't have yet). The "data" value for
// every custom slider type is a plain text field instead, with a
// placeholder describing the expected format.
import Button from '@app/components/Common/Button';
import {
  CUSTOM_SLIDER_TYPES,
  DiscoverSliderType,
  type DiscoverSlider,
  sliderTitles,
} from '@app/components/Discover/constants';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import { PlusIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useIntl } from 'react-intl';
import * as Yup from 'yup';

const messages = defineMessages('components.Discover.CreateSlider', {
  addSlider: 'Add Slider',
  editSlider: 'Edit Slider',
  slidertype: 'Slider Type',
  slidername: 'Slider Name',
  dataplaceholder: 'Data',
  datahelptmdbmoviekeyword: 'Comma-separated TMDB keyword IDs',
  datahelptmdbtvkeyword: 'Comma-separated TMDB keyword IDs',
  datahelptmdbmoviegenre: 'TMDB genre ID',
  datahelptmdbtvgenre: 'TMDB genre ID',
  datahelptmdbstudio: 'TMDB company/studio ID',
  datahelptmdbnetwork: 'TMDB network ID',
  datahelptmdbsearch: 'Search query',
  datahelptmdbmoviestreamingservices: 'watchRegion,providerId1|providerId2',
  datahelptmdbtvstreamingservices: 'watchRegion,providerId1|providerId2',
  addsuccess: 'Created new slider and saved discover customization settings.',
  addfail: 'Failed to create new slider.',
  editsuccess: 'Edited slider and saved discover customization settings.',
  editfail: 'Failed to edit slider.',
  validationtitlerequired: 'You must provide a title.',
  validationdatarequired: 'You must provide a data value.',
});

type CreateSliderProps = {
  onCreate: () => void;
  slider?: Partial<DiscoverSlider>;
};

const dataHelpMessageKey: Record<number, keyof typeof messages> = {
  [DiscoverSliderType.TMDB_MOVIE_KEYWORD]: 'datahelptmdbmoviekeyword',
  [DiscoverSliderType.TMDB_TV_KEYWORD]: 'datahelptmdbtvkeyword',
  [DiscoverSliderType.TMDB_MOVIE_GENRE]: 'datahelptmdbmoviegenre',
  [DiscoverSliderType.TMDB_TV_GENRE]: 'datahelptmdbtvgenre',
  [DiscoverSliderType.TMDB_STUDIO]: 'datahelptmdbstudio',
  [DiscoverSliderType.TMDB_NETWORK]: 'datahelptmdbnetwork',
  [DiscoverSliderType.TMDB_SEARCH]: 'datahelptmdbsearch',
  [DiscoverSliderType.TMDB_MOVIE_STREAMING_SERVICES]:
    'datahelptmdbmoviestreamingservices',
  [DiscoverSliderType.TMDB_TV_STREAMING_SERVICES]:
    'datahelptmdbtvstreamingservices',
};

const sliderTypeTitleKey: Record<number, keyof typeof sliderTitles> = {
  [DiscoverSliderType.TMDB_MOVIE_KEYWORD]: 'tmdbmoviekeyword',
  [DiscoverSliderType.TMDB_TV_KEYWORD]: 'tmdbtvkeyword',
  [DiscoverSliderType.TMDB_MOVIE_GENRE]: 'tmdbmoviegenre',
  [DiscoverSliderType.TMDB_TV_GENRE]: 'tmdbtvgenre',
  [DiscoverSliderType.TMDB_STUDIO]: 'tmdbstudio',
  [DiscoverSliderType.TMDB_NETWORK]: 'tmdbnetwork',
  [DiscoverSliderType.TMDB_SEARCH]: 'tmdbsearch',
  [DiscoverSliderType.TMDB_MOVIE_STREAMING_SERVICES]:
    'tmdbmoviestreamingservices',
  [DiscoverSliderType.TMDB_TV_STREAMING_SERVICES]:
    'tmdbtvstreamingservices',
};

const CreateSlider = ({ onCreate, slider }: CreateSliderProps) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const isEditing = !!slider?.id;

  const CreateSliderSchema = Yup.object().shape({
    type: Yup.number().required(),
    title: Yup.string().required(
      intl.formatMessage(messages.validationtitlerequired)
    ),
    data: Yup.string().required(
      intl.formatMessage(messages.validationdatarequired)
    ),
  });

  return (
    <Formik
      initialValues={{
        type: slider?.type ?? DiscoverSliderType.TMDB_MOVIE_KEYWORD,
        title: slider?.title ?? '',
        data: slider?.data ?? '',
      }}
      validationSchema={CreateSliderSchema}
      onSubmit={async (values, { resetForm }) => {
        try {
          if (isEditing) {
            await axios.put(`/api/v1/settings/discover/${slider?.id}`, {
              type: Number(values.type),
              title: values.title,
              data: values.data,
            });
            addToast(intl.formatMessage(messages.editsuccess), {
              appearance: 'success',
              autoDismiss: true,
            });
          } else {
            await axios.post('/api/v1/settings/discover/add', {
              type: Number(values.type),
              title: values.title,
              data: values.data,
            });
            addToast(intl.formatMessage(messages.addsuccess), {
              appearance: 'success',
              autoDismiss: true,
            });
          }
          resetForm();
          onCreate();
        } catch {
          addToast(
            intl.formatMessage(
              isEditing ? messages.editfail : messages.addfail
            ),
            {
              appearance: 'error',
              autoDismiss: true,
            }
          );
        }
      }}
    >
      {({ errors, touched, values, isSubmitting }) => (
        <Form>
          <div className="form-row">
            <label htmlFor="type" className="text-label">
              {intl.formatMessage(messages.slidertype)}
            </label>
            <div className="form-input-area">
              <Field as="select" id="type" name="type" className="w-full">
                {CUSTOM_SLIDER_TYPES.map((type) => (
                  <option key={`slider-type-${type}`} value={type}>
                    {intl.formatMessage(
                      sliderTitles[sliderTypeTitleKey[type]]
                    )}
                  </option>
                ))}
              </Field>
            </div>
          </div>
          <div className="form-row">
            <label htmlFor="title" className="text-label">
              {intl.formatMessage(messages.slidername)}
            </label>
            <div className="form-input-area">
              <Field
                id="title"
                name="title"
                type="text"
                className="w-full"
                placeholder={intl.formatMessage(messages.slidername)}
              />
              {errors.title && touched.title && (
                <div className="error">{errors.title}</div>
              )}
            </div>
          </div>
          <div className="form-row">
            <label htmlFor="data" className="text-label">
              {intl.formatMessage(messages.dataplaceholder)}
            </label>
            <div className="form-input-area">
              <Field
                id="data"
                name="data"
                type="text"
                className="w-full"
                placeholder={intl.formatMessage(
                  messages[dataHelpMessageKey[Number(values.type)]]
                )}
              />
              {errors.data && touched.data && (
                <div className="error">{errors.data}</div>
              )}
            </div>
          </div>
          <Button
            buttonType="primary"
            type="submit"
            disabled={isSubmitting}
            className="mt-2 w-full sm:w-auto"
          >
            <PlusIcon />
            <span>
              {intl.formatMessage(
                isEditing ? messages.editSlider : messages.addSlider
              )}
            </span>
          </Button>
        </Form>
      )}
    </Formik>
  );
};

export default CreateSlider;
