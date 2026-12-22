// Trimmed from upstream's UserNotificationsPushover: no live
// /pushover/sounds API lookup (this rewrite doesn't proxy Pushover's sound
// list), so the dropdown only ever offers "Device Default".
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import NotificationTypeSelector from '@app/components/NotificationTypeSelector';
import useSettings from '@app/hooks/useSettings';
import useToasts from '@app/hooks/useToasts';
import { useUser } from '@app/hooks/useUser';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useRouter } from 'next/router';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import * as Yup from 'yup';

interface UserSettingsNotificationsResponse {
  discordIds: string[];
  pushbulletAccessToken?: string;
  pushoverApplicationToken?: string;
  pushoverUserKey?: string;
  pushoverSound?: string;
  telegramChatId?: string;
  telegramSendSilently: boolean;
  notificationTypes: Record<string, number>;
}

const messages = defineMessages(
  'components.UserProfile.UserSettings.UserNotificationSettings',
  {
    pushoversettingssaved: 'Pushover notification settings saved successfully!',
    pushoversettingsfailed: 'Pushover notification settings failed to save.',
    pushoverApplicationToken: 'Application API Token',
    pushoverAppTokenTip: 'Register an application for use with {applicationTitle}',
    pushoverUserKey: 'User or Group Key',
    pushoverUserKeyTipText: 'Your 30-character user or group identifier',
    sound: 'Notification Sound',
    deviceDefault: 'Device Default',
    validationPushoverApplicationToken: 'You must provide a valid application token',
    validationPushoverUserKey: 'You must provide a valid user or group key',
  }
);

const UserNotificationsPushover = () => {
  const intl = useIntl();
  const settings = useSettings();
  const { addToast } = useToasts();
  const router = useRouter();
  const { user } = useUser({ id: Number(router.query.userId) });
  const {
    data,
    error,
    mutate: revalidate,
  } = useSWR<UserSettingsNotificationsResponse>(
    user ? `/api/v1/user/${user?.id}/settings/notifications` : null
  );

  const Schema = Yup.object().shape({
    pushoverApplicationToken: Yup.string()
      .when('types', {
        is: (types: number) => !!types,
        then: (schema) =>
          schema.nullable().required(intl.formatMessage(messages.validationPushoverApplicationToken)),
        otherwise: (schema) => schema.nullable(),
      })
      .matches(
        /^([a-z\d]{30}|\*{16})$/i,
        intl.formatMessage(messages.validationPushoverApplicationToken)
      ),
    pushoverUserKey: Yup.string()
      .when('types', {
        is: (types: number) => !!types,
        then: (schema) =>
          schema.nullable().required(intl.formatMessage(messages.validationPushoverUserKey)),
        otherwise: (schema) => schema.nullable(),
      })
      .matches(/^([a-z\d]{30}|\*{16})$/i, intl.formatMessage(messages.validationPushoverUserKey)),
  });

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  return (
    <Formik
      initialValues={{
        pushoverApplicationToken: data?.pushoverApplicationToken,
        pushoverUserKey: data?.pushoverUserKey,
        pushoverSound: data?.pushoverSound,
        types: data?.notificationTypes.pushover ?? 0,
      }}
      validationSchema={Schema}
      enableReinitialize
      onSubmit={async (values) => {
        try {
          await axios.post(`/api/v1/user/${user?.id}/settings/notifications`, {
            discordIds: data?.discordIds,
            pushbulletAccessToken: data?.pushbulletAccessToken,
            pushoverApplicationToken: values.pushoverApplicationToken,
            pushoverUserKey: values.pushoverUserKey,
            pushoverSound: values.pushoverSound,
            telegramChatId: data?.telegramChatId,
            telegramSendSilently: data?.telegramSendSilently,
            notificationTypes: {
              ...data?.notificationTypes,
              pushover: values.types,
            },
          });
          addToast(intl.formatMessage(messages.pushoversettingssaved), {
            appearance: 'success',
            autoDismiss: true,
          });
        } catch {
          addToast(intl.formatMessage(messages.pushoversettingsfailed), {
            appearance: 'error',
            autoDismiss: true,
          });
        } finally {
          revalidate();
        }
      }}
    >
      {({ errors, touched, isSubmitting, isValid, values, setFieldValue, setFieldTouched }) => (
        <Form className="section">
          <div className="form-row">
            <label htmlFor="pushoverApplicationToken" className="text-label">
              {intl.formatMessage(messages.pushoverApplicationToken)}
              <span className="label-required">*</span>
              <span className="label-tip">
                {intl.formatMessage(messages.pushoverAppTokenTip, {
                  applicationTitle: settings.currentSettings.applicationTitle,
                })}
              </span>
            </label>
            <div className="form-input-area">
              <div className="form-input-field">
                <Field id="pushoverApplicationToken" name="pushoverApplicationToken" type="text" />
              </div>
              {errors.pushoverApplicationToken && touched.pushoverApplicationToken && (
                <div className="error">{errors.pushoverApplicationToken as string}</div>
              )}
            </div>
          </div>
          <div className="form-row">
            <label htmlFor="pushoverUserKey" className="text-label">
              {intl.formatMessage(messages.pushoverUserKey)}
              <span className="label-tip">{intl.formatMessage(messages.pushoverUserKeyTipText)}</span>
            </label>
            <div className="form-input-area">
              <div className="form-input-field">
                <Field id="pushoverUserKey" name="pushoverUserKey" type="text" />
              </div>
              {errors.pushoverUserKey && touched.pushoverUserKey && (
                <div className="error">{errors.pushoverUserKey as string}</div>
              )}
            </div>
          </div>
          <div className="form-row">
            <label htmlFor="pushoverSound" className="text-label">
              {intl.formatMessage(messages.sound)}
            </label>
            <div className="form-input-area">
              <div className="form-input-field">
                <Field as="select" id="pushoverSound" name="pushoverSound">
                  <option value="">{intl.formatMessage(messages.deviceDefault)}</option>
                </Field>
              </div>
            </div>
          </div>
          <NotificationTypeSelector
            user={user}
            currentTypes={values.types}
            onUpdate={(newTypes) => {
              setFieldValue('types', newTypes);
              setFieldTouched('types');
            }}
            error={errors.types && touched.types ? (errors.types as string) : undefined}
          />
          <div className="actions">
            <div className="flex justify-end">
              <span className="ml-3 inline-flex rounded-md shadow-sm">
                <Button buttonType="primary" type="submit" disabled={isSubmitting || !isValid}>
                  {isSubmitting
                    ? intl.formatMessage(globalMessages.saving)
                    : intl.formatMessage(globalMessages.save)}
                </Button>
              </span>
            </div>
          </div>
        </Form>
      )}
    </Formik>
  );
};

export default UserNotificationsPushover;
