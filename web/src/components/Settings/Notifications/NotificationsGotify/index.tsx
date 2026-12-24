import Alert from '@app/components/Common/Alert';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import SensitiveInput from '@app/components/Common/SensitiveInput';
import NotificationTypeSelector from '@app/components/NotificationTypeSelector';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownOnSquareIcon, BeakerIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import * as Yup from 'yup';

const messages = defineMessages('components.Settings.Notifications', {
  agentenabled: 'Enable Agent',
  url: 'Server URL',
  token: 'Application Token',
  priority: 'Priority',
  gotifysettingssaved: 'Gotify notification settings saved successfully!',
  gotifysettingsfailed: 'Gotify notification settings failed to save.',
  toastGotifyTestSending: 'Sending Gotify test notification…',
  toastGotifyTestSuccess: 'Gotify test notification sent!',
  toastGotifyTestFailed: 'Gotify test notification failed to send.',
  validationUrl: 'You must provide a valid URL',
  validationTypes: 'You must select at least one notification type',
  gotifySetupInstructions:
    'Requires a Gotify server you run or have access to. In its own web UI, go to Apps \u2192 Create Application to get a Server URL and Application Token to enter below.',
});

const NotificationsGotify = () => {
  const intl = useIntl();
  const { addToast, removeToast } = useToasts();
  const [isTesting, setIsTesting] = useState(false);
  const {
    data,
    error,
    mutate: revalidate,
  } = useSWR('/api/v1/settings/notifications/gotify');

  const Schema = Yup.object().shape({
    url: Yup.string()
      .when('enabled', {
        is: true,
        then: (schema) =>
          schema.nullable().required(intl.formatMessage(messages.validationUrl)),
        otherwise: (schema) => schema.nullable(),
      })
      .url(intl.formatMessage(messages.validationUrl)),
    token: Yup.string().when('enabled', {
      is: true,
      then: (schema) => schema.required(),
      otherwise: (schema) => schema.nullable(),
    }),
  });

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  return (
    <Formik
      initialValues={{
        enabled: data.enabled,
        types: data.types,
        url: data.url,
        token: data.token,
        priority: data.priority ?? 0,
      }}
      validationSchema={Schema}
      onSubmit={async (values) => {
        try {
          await axios.post('/api/v1/settings/notifications/gotify', values);
          addToast(intl.formatMessage(messages.gotifysettingssaved), {
            appearance: 'success',
            autoDismiss: true,
          });
        } catch {
          addToast(intl.formatMessage(messages.gotifysettingsfailed), {
            appearance: 'error',
            autoDismiss: true,
          });
        } finally {
          revalidate();
        }
      }}
    >
      {({ errors, touched, isSubmitting, values, isValid, setFieldValue, setFieldTouched }) => {
        const testSettings = async () => {
          setIsTesting(true);
          let toastId: string | undefined;
          try {
            addToast(
              intl.formatMessage(messages.toastGotifyTestSending),
              { autoDismiss: false, appearance: 'info' },
              (id) => {
                toastId = id;
              }
            );
            await axios.post('/api/v1/settings/notifications/gotify/test', values);
            if (toastId) removeToast(toastId);
            addToast(intl.formatMessage(messages.toastGotifyTestSuccess), {
              autoDismiss: true,
              appearance: 'success',
            });
          } catch {
            if (toastId) removeToast(toastId);
            addToast(intl.formatMessage(messages.toastGotifyTestFailed), {
              autoDismiss: true,
              appearance: 'error',
            });
          } finally {
            setIsTesting(false);
          }
        };

        return (
          <Form className="section">
            <Alert type="info" title={intl.formatMessage(messages.gotifySetupInstructions)} />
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
              <label htmlFor="url" className="text-label">
                {intl.formatMessage(messages.url)}
                <span className="label-required">*</span>
              </label>
              <div className="form-input-area">
                <div className="form-input-field">
                  <Field id="url" name="url" type="text" inputMode="url" />
                </div>
                {errors.url && touched.url && (
                  <div className="error">{errors.url as string}</div>
                )}
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="token" className="text-label">
                {intl.formatMessage(messages.token)}
                <span className="label-required">*</span>
              </label>
              <div className="form-input-area">
                <div className="form-input-field">
                  <SensitiveInput as="field" id="token" name="token" />
                </div>
                {errors.token && touched.token && (
                  <div className="error">{errors.token as string}</div>
                )}
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="priority" className="text-label">
                {intl.formatMessage(messages.priority)}
              </label>
              <div className="form-input-area">
                <div className="form-input-field">
                  <Field id="priority" name="priority" type="number" />
                </div>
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
                    buttonType="warning"
                    disabled={isSubmitting || !isValid || isTesting}
                    onClick={(e) => {
                      e.preventDefault();
                      testSettings();
                    }}
                  >
                    <BeakerIcon />
                    <span>
                      {isTesting
                        ? intl.formatMessage(globalMessages.testing)
                        : intl.formatMessage(globalMessages.test)}
                    </span>
                  </Button>
                </span>
                <span className="ml-3 inline-flex rounded-md shadow-sm">
                  <Button
                    buttonType="primary"
                    type="submit"
                    disabled={isSubmitting || !isValid || isTesting || (values.enabled && !values.types)}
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
        );
      }}
    </Formik>
  );
};

export default NotificationsGotify;
