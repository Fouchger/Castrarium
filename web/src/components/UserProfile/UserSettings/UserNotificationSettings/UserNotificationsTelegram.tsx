import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import NotificationTypeSelector from '@app/components/NotificationTypeSelector';
import useToasts from '@app/hooks/useToasts';
import { useUser } from '@app/hooks/useUser';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useRouter } from 'next/router';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

interface UserSettingsNotificationsResponse {
  discordIds: string[];
  pushbulletAccessToken?: string;
  pushoverApplicationToken?: string;
  pushoverUserKey?: string;
  pushoverSound?: string;
  telegramChatId?: string;
  telegramMessageThreadId?: string;
  telegramSendSilently: boolean;
  notificationTypes: Record<string, number>;
}

const messages = defineMessages(
  'components.UserProfile.UserSettings.UserNotificationSettings',
  {
    telegramsettingssaved: 'Telegram notification settings saved successfully!',
    telegramsettingsfailed: 'Telegram notification settings failed to save.',
    telegramChatId: 'Chat ID',
    telegramChatIdTip:
      'Start a conversation with your bot, add the bot to the desired chat, or send a message to the group, then open "https://api.telegram.org/bot<YourBotToken>/getUpdates" to find your chat ID',
    telegramMessageThreadId: 'Thread ID',
    telegramMessageThreadIdTip:
      'If your chat is organized with topics, specify the thread ID the bot should post to',
    telegramSendSilently: 'Send Silently',
    telegramSendSilentlyTip: 'Send notifications with no sound',
  }
);

const UserNotificationsTelegram = () => {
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

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  return (
    <Formik
      initialValues={{
        telegramChatId: data?.telegramChatId,
        telegramMessageThreadId: data?.telegramMessageThreadId,
        telegramSendSilently: data?.telegramSendSilently,
        types: data?.notificationTypes.telegram ?? 0,
      }}
      enableReinitialize
      onSubmit={async (values) => {
        try {
          await axios.post(`/api/v1/user/${user?.id}/settings/notifications`, {
            discordIds: data?.discordIds,
            pushbulletAccessToken: data?.pushbulletAccessToken,
            pushoverApplicationToken: data?.pushoverApplicationToken,
            pushoverUserKey: data?.pushoverUserKey,
            pushoverSound: data?.pushoverSound,
            telegramChatId: values.telegramChatId,
            telegramMessageThreadId: values.telegramMessageThreadId,
            telegramSendSilently: values.telegramSendSilently,
            notificationTypes: {
              ...data?.notificationTypes,
              telegram: values.types,
            },
          });
          addToast(intl.formatMessage(messages.telegramsettingssaved), {
            appearance: 'success',
            autoDismiss: true,
          });
        } catch {
          addToast(intl.formatMessage(messages.telegramsettingsfailed), {
            appearance: 'error',
            autoDismiss: true,
          });
        } finally {
          revalidate();
        }
      }}
    >
      {({ errors, touched, isSubmitting, values, setFieldValue, setFieldTouched }) => (
        <Form className="section">
          <div className="form-row">
            <label htmlFor="telegramChatId" className="text-label">
              {intl.formatMessage(messages.telegramChatId)}
              <span className="label-tip">
                {intl.formatMessage(messages.telegramChatIdTip)}
              </span>
            </label>
            <div className="form-input-area">
              <div className="form-input-field">
                <Field id="telegramChatId" name="telegramChatId" type="text" />
              </div>
            </div>
          </div>
          <div className="form-row">
            <label htmlFor="telegramMessageThreadId" className="text-label">
              {intl.formatMessage(messages.telegramMessageThreadId)}
              <span className="label-tip">
                {intl.formatMessage(messages.telegramMessageThreadIdTip)}
              </span>
            </label>
            <div className="form-input-area">
              <div className="form-input-field">
                <Field
                  id="telegramMessageThreadId"
                  name="telegramMessageThreadId"
                  type="text"
                />
              </div>
            </div>
          </div>
          <div className="form-row">
            <label htmlFor="telegramSendSilently" className="checkbox-label">
              {intl.formatMessage(messages.telegramSendSilently)}
              <span className="label-tip">
                {intl.formatMessage(messages.telegramSendSilentlyTip)}
              </span>
            </label>
            <div className="form-input-area">
              <Field
                type="checkbox"
                id="telegramSendSilently"
                name="telegramSendSilently"
              />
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
                <Button buttonType="primary" type="submit" disabled={isSubmitting}>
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

export default UserNotificationsTelegram;
