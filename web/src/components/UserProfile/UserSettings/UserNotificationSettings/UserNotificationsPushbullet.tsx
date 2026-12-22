import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import SensitiveInput from '@app/components/Common/SensitiveInput';
import NotificationTypeSelector from '@app/components/NotificationTypeSelector';
import useToasts from '@app/hooks/useToasts';
import { useUser } from '@app/hooks/useUser';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import axios from 'axios';
import { Form, Formik } from 'formik';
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
    pushbulletsettingssaved: 'Pushbullet notification settings saved successfully!',
    pushbulletsettingsfailed: 'Pushbullet notification settings failed to save.',
    pushbulletAccessToken: 'Access Token',
    pushbulletTokenTip: 'Create a token from your Account Settings',
    validationPushbulletAccessToken: 'You must provide an access token',
  }
);

const UserNotificationsPushbullet = () => {
  const intl = useIntl();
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
    pushbulletAccessToken: Yup.string().when('types', {
      is: (types: number) => !!types,
      then: (schema) =>
        schema.nullable().required(intl.formatMessage(messages.validationPushbulletAccessToken)),
      otherwise: (schema) => schema.nullable(),
    }),
  });

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  return (
    <Formik
      initialValues={{
        pushbulletAccessToken: data?.pushbulletAccessToken,
        types: data?.notificationTypes.pushbullet ?? 0,
      }}
      validationSchema={Schema}
      enableReinitialize
      onSubmit={async (values) => {
        try {
          await axios.post(`/api/v1/user/${user?.id}/settings/notifications`, {
            discordIds: data?.discordIds,
            pushbulletAccessToken: values.pushbulletAccessToken,
            pushoverApplicationToken: data?.pushoverApplicationToken,
            pushoverUserKey: data?.pushoverUserKey,
            pushoverSound: data?.pushoverSound,
            telegramChatId: data?.telegramChatId,
            telegramSendSilently: data?.telegramSendSilently,
            notificationTypes: {
              ...data?.notificationTypes,
              pushbullet: values.types,
            },
          });
          addToast(intl.formatMessage(messages.pushbulletsettingssaved), {
            appearance: 'success',
            autoDismiss: true,
          });
        } catch {
          addToast(intl.formatMessage(messages.pushbulletsettingsfailed), {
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
            <label htmlFor="pushbulletAccessToken" className="text-label">
              {intl.formatMessage(messages.pushbulletAccessToken)}
              <span className="label-required">*</span>
              <span className="label-tip">
                {intl.formatMessage(messages.pushbulletTokenTip)}
              </span>
            </label>
            <div className="form-input-area">
              <div className="form-input-field">
                <SensitiveInput
                  as="field"
                  id="pushbulletAccessToken"
                  name="pushbulletAccessToken"
                  type="text"
                />
              </div>
              {errors.pushbulletAccessToken && touched.pushbulletAccessToken && (
                <div className="error">{errors.pushbulletAccessToken as string}</div>
              )}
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

export default UserNotificationsPushbullet;
