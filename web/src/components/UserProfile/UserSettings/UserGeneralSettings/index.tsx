// Trimmed from upstream's UserGeneralSettings: quota and Plex-watchlist-sync
// fields are dropped (no Radarr/Sonarr quota or Plex-watchlist-sync feature
// in this rewrite). Display language, Discover region/language and
// streaming region are kept, using the same selectors Settings > General
// already ported.
import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import ErrorPage from '@app/components/Common/ErrorPage';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import LanguageSelector from '@app/components/LanguageSelector';
import RegionSelector from '@app/components/RegionSelector';
import { availableLanguages } from '@app/context/LanguageContext';
import useLocale from '@app/hooks/useLocale';
import useSettings from '@app/hooks/useSettings';
import { Permission, UserType, useUser } from '@app/hooks/useUser';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownOnSquareIcon } from '@heroicons/react/24/outline';
import type { AvailableLocale } from '@server/types/languages';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useRouter } from 'next/router';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import * as Yup from 'yup';

const messages = defineMessages(
  'components.UserProfile.UserSettings.UserGeneralSettings',
  {
    general: 'General',
    generalsettings: 'General Settings',
    displayName: 'Display Name',
    email: 'Email',
    accounttype: 'Account Type',
    plexuser: 'Plex User',
    localuser: 'Local User',
    role: 'Role',
    owner: 'Owner',
    admin: 'Admin',
    user: 'User',
    toastSettingsSuccess: 'Settings saved successfully!',
    toastSettingsFailure: 'Something went wrong while saving settings.',
    toastSettingsFailureEmail: 'This email is already taken!',
    validationemailrequired: 'Email required',
    validationemailformat: 'Valid email required',
    applanguage: 'Display Language',
    languageDefault: 'Default ({language})',
    discoverRegion: 'Discover Region',
    discoverRegionTip: 'Filter content by regional availability',
    originallanguage: 'Discover Language',
    originallanguageTip: 'Filter content by original language',
    streamingRegion: 'Streaming Region',
    streamingRegionTip: 'Show streaming sites by regional availability',
  }
);

interface UserSettingsGeneralResponse {
  username: string;
  email: string;
  locale?: string;
  discoverRegion?: string;
  originalLanguage?: string;
  streamingRegion?: string;
}

const UserGeneralSettings = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { locale, setLocale } = useLocale();
  const { currentSettings } = useSettings();
  const router = useRouter();
  const {
    user,
    hasPermission,
    revalidate: revalidateUser,
  } = useUser({ id: Number(router.query.userId) });
  const { user: currentUser } = useUser();
  const {
    data,
    error,
    mutate: revalidate,
  } = useSWR<UserSettingsGeneralResponse>(
    user ? `/api/v1/user/${user?.id}/settings/main` : null
  );

  const UserGeneralSettingsSchema = Yup.object().shape({
    email: Yup.string()
      .email(intl.formatMessage(messages.validationemailformat))
      .required(intl.formatMessage(messages.validationemailrequired)),
  });

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  if (!data) {
    return <ErrorPage statusCode={500} />;
  }

  return (
    <>
      <PageTitle
        title={[
          intl.formatMessage(messages.general),
          intl.formatMessage(globalMessages.usersettings),
        ]}
      />
      <div className="mb-6">
        <h3 className="heading">
          {intl.formatMessage(messages.generalsettings)}
        </h3>
      </div>
      <Formik
        initialValues={{
          displayName: data?.username !== user?.email ? data?.username : '',
          email: data?.email?.includes('@') ? data.email : '',
          locale: data?.locale,
          discoverRegion: data?.discoverRegion,
          originalLanguage: data?.originalLanguage,
          streamingRegion: data?.streamingRegion,
        }}
        validationSchema={UserGeneralSettingsSchema}
        enableReinitialize
        onSubmit={async (values) => {
          try {
            await axios.post(`/api/v1/user/${user?.id}/settings/main`, {
              username: values.displayName,
              email: values.email,
              locale: values.locale,
              discoverRegion: values.discoverRegion,
              originalLanguage: values.originalLanguage,
              streamingRegion: values.streamingRegion,
            });

            if (currentUser?.id === user?.id && setLocale) {
              setLocale(
                (values.locale
                  ? values.locale
                  : currentSettings.locale) as AvailableLocale
              );
            }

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
            revalidateUser();
          }
        }}
      >
        {({ errors, touched, isSubmitting, isValid, values, setFieldValue }) => (
          <Form className="section">
            <div className="form-row">
              <label className="text-label">
                {intl.formatMessage(messages.accounttype)}
              </label>
              <div className="mb-1 text-sm font-medium leading-5 text-gray-600 dark:text-gray-400 sm:mt-2">
                <div className="flex max-w-lg items-center">
                  {user?.userType === UserType.PLEX ? (
                    <Badge badgeType="warning">
                      {intl.formatMessage(messages.plexuser)}
                    </Badge>
                  ) : (
                    <Badge badgeType="default">
                      {intl.formatMessage(messages.localuser)}
                    </Badge>
                  )}
                </div>
              </div>
            </div>
            <div className="form-row">
              <label className="text-label">
                {intl.formatMessage(messages.role)}
              </label>
              <div className="mb-1 text-sm font-medium leading-5 text-gray-600 dark:text-gray-400 sm:mt-2">
                <div className="flex max-w-lg items-center">
                  {user?.id === 1
                    ? intl.formatMessage(messages.owner)
                    : hasPermission(Permission.ADMIN)
                      ? intl.formatMessage(messages.admin)
                      : intl.formatMessage(messages.user)}
                </div>
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="displayName" className="text-label">
                {intl.formatMessage(messages.displayName)}
              </label>
              <div className="form-input-area">
                <div className="form-input-field">
                  <Field
                    id="displayName"
                    name="displayName"
                    type="text"
                    placeholder={user?.plexUsername || user?.email}
                  />
                </div>
                {errors.displayName && touched.displayName && (
                  <div className="error">{errors.displayName}</div>
                )}
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="email" className="text-label">
                {intl.formatMessage(messages.email)}
                <span className="label-required">*</span>
              </label>
              <div className="form-input-area">
                <div className="form-input-field">
                  <Field
                    id="email"
                    name="email"
                    type="text"
                    placeholder="example@domain.com"
                    disabled={user?.userType === UserType.PLEX}
                  />
                </div>
                {errors.email && touched.email && (
                  <div className="error">{errors.email}</div>
                )}
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="locale" className="text-label">
                {intl.formatMessage(messages.applanguage)}
              </label>
              <div className="form-input-area">
                <div className="form-input-field">
                  <Field as="select" id="locale" name="locale">
                    <option value="" lang={locale}>
                      {intl.formatMessage(messages.languageDefault, {
                        language:
                          availableLanguages[currentSettings.locale].display,
                      })}
                    </option>
                    {(
                      Object.keys(
                        availableLanguages
                      ) as (keyof typeof availableLanguages)[]
                    ).map((key) => (
                      <option
                        key={key}
                        value={availableLanguages[key].code}
                        lang={availableLanguages[key].code}
                      >
                        {availableLanguages[key].display}
                      </option>
                    ))}
                  </Field>
                </div>
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="discoverRegion" className="text-label">
                <span>{intl.formatMessage(messages.discoverRegion)}</span>
                <span className="label-tip">
                  {intl.formatMessage(messages.discoverRegionTip)}
                </span>
              </label>
              <div className="form-input-area">
                <div className="form-input-field relative z-[22]">
                  <RegionSelector
                    name="discoverRegion"
                    value={values.discoverRegion ?? ''}
                    isUserSetting
                    onChange={setFieldValue}
                  />
                </div>
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="originalLanguage" className="text-label">
                <span>{intl.formatMessage(messages.originallanguage)}</span>
                <span className="label-tip">
                  {intl.formatMessage(messages.originallanguageTip)}
                </span>
              </label>
              <div className="form-input-area">
                <div className="form-input-field relative z-[21]">
                  <LanguageSelector
                    setFieldValue={setFieldValue}
                    serverValue={currentSettings.originalLanguage}
                    value={values.originalLanguage}
                    isUserSettings
                  />
                </div>
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="streamingRegionTip" className="text-label">
                <span>{intl.formatMessage(messages.streamingRegion)}</span>
                <span className="label-tip">
                  {intl.formatMessage(messages.streamingRegionTip)}
                </span>
              </label>
              <div className="form-input-area">
                <div className="form-input-field relative z-20">
                  <RegionSelector
                    name="streamingRegion"
                    value={values.streamingRegion || ''}
                    isUserSetting
                    onChange={setFieldValue}
                    regionType="streaming"
                    disableAll
                  />
                </div>
              </div>
            </div>
            <div className="actions">
              <div className="flex justify-end">
                <span className="ml-3 inline-flex rounded-md shadow-sm">
                  <Button
                    buttonType="primary"
                    type="submit"
                    disabled={isSubmitting || !isValid}
                  >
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
    </>
  );
};

export default UserGeneralSettings;
