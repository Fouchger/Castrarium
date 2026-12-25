// Mirrors Radarr's/Sonarr's own Settings > UI tab (Calendar/Movies/Dates/
// Style sections) — see issue #268. No Seerr/Jellyseerr upstream
// equivalent, same rationale as Theme/ColorImpairedMode (issue #75), which
// moved here from Settings > General to match that upstream layout.
// Display Language already lives on Settings > General ("Display
// Language") and isn't duplicated here.
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownOnSquareIcon } from '@heroicons/react/24/outline';
import type { Main as MainSettings } from '@server/lib/settings';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useIntl } from 'react-intl';
import useSWR, { mutate } from 'swr';

const messages = defineMessages('components.Settings.SettingsUI', {
  ui: 'UI',
  uisettings: 'UI Settings',
  uisettingsDescription:
    "Configure Castrarium's calendar, date, and theme display settings.",
  calendar: 'Calendar',
  calendarFirstDayOfWeek: 'First Day of Week',
  firstDayOfWeekSunday: 'Sunday',
  firstDayOfWeekMonday: 'Monday',
  calendarWeekColumnHeader: 'Week Column Header',
  weekColumnHeaderDayDate: 'Tue 3/25',
  weekColumnHeaderDayFullDate: 'Tuesday 3/25',
  weekColumnHeaderShortDate: '3/25',
  weekColumnHeaderDayOnly: '25',
  movies: 'Movies',
  movieRuntimeFormat: 'Runtime Format',
  runtimeFormatHoursMinutes: '1h 15m',
  runtimeFormatMinutes: '75 minutes',
  dates: 'Dates',
  shortDateFormat: 'Short Date Format',
  longDateFormat: 'Long Date Format',
  timeFormat: 'Time Format',
  timeFormat12h: '5pm/5:30pm',
  timeFormat24h: '17:00/17:30',
  showRelativeDates: 'Show Relative Dates',
  showRelativeDatesTip: 'Show relative (Today/Yesterday/etc) or absolute dates',
  style: 'Style',
  theme: 'Theme',
  themeTip: 'Change the application theme. "Auto" follows your device/browser setting.',
  themeLight: 'Light',
  themeDark: 'Dark',
  themeAuto: 'Auto',
  colorImpairedMode: 'Color-Impaired Mode',
  colorImpairedModeTip:
    'Altered style to allow color-impaired users to better distinguish color-coded information',
  toastSettingsSuccess: 'Settings saved successfully!',
  toastSettingsFailure: 'Something went wrong while saving settings.',
});

const sectionHeadingClass =
  'mb-2 mt-8 border-b border-gray-300 pb-2 text-lg font-semibold text-gray-700 first:mt-0 dark:border-gray-700 dark:text-gray-200';

const SettingsUI = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const {
    data,
    error,
    mutate: revalidate,
  } = useSWR<MainSettings['uiSettings'] & Pick<MainSettings, 'theme' | 'colorImpairedMode'>>(
    '/api/v1/settings/ui'
  );

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  return (
    <>
      <PageTitle
        title={[
          intl.formatMessage(messages.ui),
          intl.formatMessage(globalMessages.settings),
        ]}
      />
      <div className="mb-6">
        <h3 className="heading">{intl.formatMessage(messages.uisettings)}</h3>
        <p className="description">
          {intl.formatMessage(messages.uisettingsDescription)}
        </p>
      </div>
      <div className="section">
        <Formik
          initialValues={{
            calendarFirstDayOfWeek: data?.calendarFirstDayOfWeek ?? 'sunday',
            calendarWeekColumnHeader: data?.calendarWeekColumnHeader ?? 'dayDate',
            movieRuntimeFormat: data?.movieRuntimeFormat ?? 'minutes',
            shortDateFormat: data?.shortDateFormat ?? 'monthDayYear',
            longDateFormat: data?.longDateFormat ?? 'dayMonthYear',
            timeFormat: data?.timeFormat ?? '12h',
            showRelativeDates: data?.showRelativeDates ?? true,
            theme: data?.theme ?? 'dark',
            colorImpairedMode: data?.colorImpairedMode ?? false,
          }}
          enableReinitialize
          onSubmit={async (values) => {
            try {
              await axios.post('/api/v1/settings/ui', values);
              mutate('/api/v1/settings/public');

              addToast(intl.formatMessage(messages.toastSettingsSuccess), {
                autoDismiss: true,
                appearance: 'success',
              });
            } catch {
              addToast(intl.formatMessage(messages.toastSettingsFailure), {
                autoDismiss: true,
                appearance: 'error',
              });
            } finally {
              revalidate();
            }
          }}
        >
          {({ isSubmitting, values, setFieldValue }) => (
            <Form className="section" data-testid="settings-ui-form">
              <h4 className={sectionHeadingClass}>
                {intl.formatMessage(messages.calendar)}
              </h4>
              <div className="form-row">
                <label htmlFor="calendarFirstDayOfWeek" className="text-label">
                  {intl.formatMessage(messages.calendarFirstDayOfWeek)}
                </label>
                <div className="form-input-area">
                  <div className="form-input-field">
                    <Field
                      as="select"
                      id="calendarFirstDayOfWeek"
                      name="calendarFirstDayOfWeek"
                    >
                      <option value="sunday">
                        {intl.formatMessage(messages.firstDayOfWeekSunday)}
                      </option>
                      <option value="monday">
                        {intl.formatMessage(messages.firstDayOfWeekMonday)}
                      </option>
                    </Field>
                  </div>
                </div>
              </div>
              <div className="form-row">
                <label htmlFor="calendarWeekColumnHeader" className="text-label">
                  {intl.formatMessage(messages.calendarWeekColumnHeader)}
                </label>
                <div className="form-input-area">
                  <div className="form-input-field">
                    <Field
                      as="select"
                      id="calendarWeekColumnHeader"
                      name="calendarWeekColumnHeader"
                    >
                      <option value="dayDate">
                        {intl.formatMessage(messages.weekColumnHeaderDayDate)}
                      </option>
                      <option value="dayFullDate">
                        {intl.formatMessage(messages.weekColumnHeaderDayFullDate)}
                      </option>
                      <option value="shortDate">
                        {intl.formatMessage(messages.weekColumnHeaderShortDate)}
                      </option>
                      <option value="dayOnly">
                        {intl.formatMessage(messages.weekColumnHeaderDayOnly)}
                      </option>
                    </Field>
                  </div>
                </div>
              </div>

              <h4 className={sectionHeadingClass}>
                {intl.formatMessage(messages.movies)}
              </h4>
              <div className="form-row">
                <label htmlFor="movieRuntimeFormat" className="text-label">
                  {intl.formatMessage(messages.movieRuntimeFormat)}
                </label>
                <div className="form-input-area">
                  <div className="form-input-field">
                    <Field as="select" id="movieRuntimeFormat" name="movieRuntimeFormat">
                      <option value="hoursMinutes">
                        {intl.formatMessage(messages.runtimeFormatHoursMinutes)}
                      </option>
                      <option value="minutes">
                        {intl.formatMessage(messages.runtimeFormatMinutes)}
                      </option>
                    </Field>
                  </div>
                </div>
              </div>

              <h4 className={sectionHeadingClass}>
                {intl.formatMessage(messages.dates)}
              </h4>
              <div className="form-row">
                <label htmlFor="shortDateFormat" className="text-label">
                  {intl.formatMessage(messages.shortDateFormat)}
                </label>
                <div className="form-input-area">
                  <div className="form-input-field">
                    <Field as="select" id="shortDateFormat" name="shortDateFormat">
                      <option value="monthDayYear">Mar 25 2014</option>
                      <option value="slashUS">03/25/2014</option>
                      <option value="slashEU">25/03/2014</option>
                      <option value="iso">2014-03-25</option>
                    </Field>
                  </div>
                </div>
              </div>
              <div className="form-row">
                <label htmlFor="longDateFormat" className="text-label">
                  {intl.formatMessage(messages.longDateFormat)}
                </label>
                <div className="form-input-area">
                  <div className="form-input-field">
                    <Field as="select" id="longDateFormat" name="longDateFormat">
                      <option value="dayMonthYear">
                        Tuesday, March 25, 2014
                      </option>
                      <option value="dayDateMonthYear">
                        Tuesday 25 March 2014
                      </option>
                    </Field>
                  </div>
                </div>
              </div>
              <div className="form-row">
                <label htmlFor="timeFormat" className="text-label">
                  {intl.formatMessage(messages.timeFormat)}
                </label>
                <div className="form-input-area">
                  <div className="form-input-field">
                    <Field as="select" id="timeFormat" name="timeFormat">
                      <option value="12h">
                        {intl.formatMessage(messages.timeFormat12h)}
                      </option>
                      <option value="24h">
                        {intl.formatMessage(messages.timeFormat24h)}
                      </option>
                    </Field>
                  </div>
                </div>
              </div>
              <div className="form-row">
                <label htmlFor="showRelativeDates" className="checkbox-label">
                  <span className="mr-2">
                    {intl.formatMessage(messages.showRelativeDates)}
                  </span>
                  <span className="label-tip">
                    {intl.formatMessage(messages.showRelativeDatesTip)}
                  </span>
                </label>
                <div className="form-input-area">
                  <Field
                    type="checkbox"
                    id="showRelativeDates"
                    name="showRelativeDates"
                    onChange={() => {
                      setFieldValue('showRelativeDates', !values.showRelativeDates);
                    }}
                  />
                </div>
              </div>

              <h4 className={sectionHeadingClass}>
                {intl.formatMessage(messages.style)}
              </h4>
              <div className="form-row">
                <label htmlFor="theme" className="text-label">
                  <span>{intl.formatMessage(messages.theme)}</span>
                  <span className="label-tip">
                    {intl.formatMessage(messages.themeTip)}
                  </span>
                </label>
                <div className="form-input-area">
                  <div className="form-input-field">
                    <Field as="select" id="theme" name="theme">
                      <option value="dark">
                        {intl.formatMessage(messages.themeDark)}
                      </option>
                      <option value="light">
                        {intl.formatMessage(messages.themeLight)}
                      </option>
                      <option value="auto">
                        {intl.formatMessage(messages.themeAuto)}
                      </option>
                    </Field>
                  </div>
                </div>
              </div>
              <div className="form-row">
                <label htmlFor="colorImpairedMode" className="checkbox-label">
                  <span className="mr-2">
                    {intl.formatMessage(messages.colorImpairedMode)}
                  </span>
                  <span className="label-tip">
                    {intl.formatMessage(messages.colorImpairedModeTip)}
                  </span>
                </label>
                <div className="form-input-area">
                  <Field
                    type="checkbox"
                    id="colorImpairedMode"
                    name="colorImpairedMode"
                    onChange={() => {
                      setFieldValue('colorImpairedMode', !values.colorImpairedMode);
                    }}
                  />
                </div>
              </div>

              <div className="actions">
                <div className="flex justify-end">
                  <span className="ml-3 inline-flex rounded-md shadow-sm">
                    <Button buttonType="primary" type="submit" disabled={isSubmitting}>
                      <ArrowDownOnSquareIcon />
                      <span>
                        {isSubmitting
                          ? intl.formatMessage(globalMessages.saving)
                          : intl.formatMessage(globalMessages.save)}
                      </span>
                    </Button>
                  </span>
                </div>
              </div>
            </Form>
          )}
        </Formik>
      </div>
    </>
  );
};

export default SettingsUI;
