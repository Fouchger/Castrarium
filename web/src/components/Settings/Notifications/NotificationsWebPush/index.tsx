// Trimmed from upstream's NotificationsWebPush: this rewrite serves no
// VAPID keys, service worker or push-subscription storage, so there is no
// Test button here (the backend's sendWebPush always fails) — just the
// same "must be served over HTTPS" warning upstream shows, since enabling
// this still does nothing useful without HTTPS.
import Alert from '@app/components/Common/Alert';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import NotificationTypeSelector from '@app/components/NotificationTypeSelector';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownOnSquareIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Settings.Notifications', {
  agentenabled: 'Enable Agent',
  embedPoster: 'Embed Poster',
  httpsRequired: 'In order to receive web push notifications, Castrarium must be served over HTTPS.',
  webpushSetupInstructions:
    'No external setup needed: enabling this lets signed-in users opt in to browser push notifications for themselves, from their own Profile \u2192 Notifications page.',
  webpushsettingssaved: 'Web push notification settings saved successfully!',
  webpushsettingsfailed: 'Web push notification settings failed to save.',
  validationTypes: 'You must select at least one notification type',
});

const NotificationsWebPush = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const {
    data,
    error,
    mutate: revalidate,
  } = useSWR('/api/v1/settings/notifications/webpush');

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  return (
    <Formik
      initialValues={{
        enabled: data.enabled,
        embedPoster: data.embedPoster,
        types: data.types,
      }}
      onSubmit={async (values) => {
        try {
          await axios.post('/api/v1/settings/notifications/webpush', values);
          addToast(intl.formatMessage(messages.webpushsettingssaved), {
            appearance: 'success',
            autoDismiss: true,
          });
        } catch {
          addToast(intl.formatMessage(messages.webpushsettingsfailed), {
            appearance: 'error',
            autoDismiss: true,
          });
        } finally {
          revalidate();
        }
      }}
    >
      {({ isSubmitting, values, isValid, touched, setFieldValue, setFieldTouched }) => (
        <Form className="section">
          <Alert type="info" title={intl.formatMessage(messages.webpushSetupInstructions)} />
          <Alert title={intl.formatMessage(messages.httpsRequired)} type="warning" />
          <div className="form-row">
            <label htmlFor="enabled" className="checkbox-label">
              {intl.formatMessage(messages.agentenabled)}
              <span className="label-required">*</span>
            </label>
            <div className="form-input-area">
              <Field type="checkbox" id="enabled" name="enabled" />
            </div>
          </div>
          <div className="form-row">
            <label htmlFor="embedPoster" className="checkbox-label">
              {intl.formatMessage(messages.embedPoster)}
            </label>
            <div className="form-input-area">
              <Field type="checkbox" id="embedPoster" name="embedPoster" />
            </div>
          </div>
          <NotificationTypeSelector
            currentTypes={values.enabled ? values.types : 0}
            onUpdate={(newTypes) => {
              setFieldValue('types', newTypes);
              setFieldTouched('types');
              if (newTypes) setFieldValue('enabled', true);
            }}
            error={
              values.enabled && !values.types && touched.types
                ? intl.formatMessage(messages.validationTypes)
                : undefined
            }
          />
          <div className="actions">
            <div className="flex justify-end">
              <span className="ml-3 inline-flex rounded-md shadow-sm">
                <Button
                  buttonType="primary"
                  type="submit"
                  disabled={isSubmitting || !isValid || (values.enabled && !values.types)}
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
  );
};

export default NotificationsWebPush;
