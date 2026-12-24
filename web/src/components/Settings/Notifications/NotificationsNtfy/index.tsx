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
  url: 'Server root URL',
  topic: 'Topic',
  priority: 'Priority',
  authMethodNone: 'None',
  authMethodUsernamePassword: 'Username/Password',
  authMethodToken: 'Access Token',
  username: 'Username',
  password: 'Password',
  token: 'Access Token',
  ntfysettingssaved: 'ntfy.sh notification settings saved successfully!',
  ntfysettingsfailed: 'ntfy.sh notification settings failed to save.',
  toastNtfyTestSending: 'Sending ntfy.sh test notification…',
  toastNtfyTestSuccess: 'ntfy.sh test notification sent!',
  toastNtfyTestFailed: 'ntfy.sh test notification failed to send.',
  validationUrl: 'You must provide a valid URL',
  validationTypes: 'You must select at least one notification type',
  ntfySetupInstructions:
    'Pick any topic name (it\u2019s just a channel \u2014 make it hard to guess, since anyone who knows it can read it) on a public server like https://ntfy.sh, or point this at your own self-hosted ntfy server. No account or authentication is needed unless the server requires one.',
});

const NotificationsNtfy = () => {
  const intl = useIntl();
  const { addToast, removeToast } = useToasts();
  const [isTesting, setIsTesting] = useState(false);
  const {
    data,
    error,
    mutate: revalidate,
  } = useSWR('/api/v1/settings/notifications/ntfy');

  const Schema = Yup.object().shape({
    url: Yup.string()
      .when('enabled', {
        is: true,
        then: (schema) =>
          schema.nullable().required(intl.formatMessage(messages.validationUrl)),
        otherwise: (schema) => schema.nullable(),
      })
      .url(intl.formatMessage(messages.validationUrl)),
    topic: Yup.string().when('enabled', {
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
        topic: data.topic,
        tags: data.tags,
        authMethodUsernamePassword: data.authMethodUsernamePassword,
        username: data.username,
        password: data.password,
        authMethodToken: data.authMethodToken,
        token: data.token,
        priority: data.priority || 3,
      }}
      validationSchema={Schema}
      onSubmit={async (values) => {
        try {
          await axios.post('/api/v1/settings/notifications/ntfy', {
            ...values,
            priority: Number(values.priority),
          });
          addToast(intl.formatMessage(messages.ntfysettingssaved), {
            appearance: 'success',
            autoDismiss: true,
          });
        } catch {
          addToast(intl.formatMessage(messages.ntfysettingsfailed), {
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
              intl.formatMessage(messages.toastNtfyTestSending),
              { autoDismiss: false, appearance: 'info' },
              (id) => {
                toastId = id;
              }
            );
            await axios.post('/api/v1/settings/notifications/ntfy/test', {
              ...values,
              priority: Number(values.priority),
            });
            if (toastId) removeToast(toastId);
            addToast(intl.formatMessage(messages.toastNtfyTestSuccess), {
              autoDismiss: true,
              appearance: 'success',
            });
          } catch {
            if (toastId) removeToast(toastId);
            addToast(intl.formatMessage(messages.toastNtfyTestFailed), {
              autoDismiss: true,
              appearance: 'error',
            });
          } finally {
            setIsTesting(false);
          }
        };

        return (
          <Form className="section">
            <Alert type="info" title={intl.formatMessage(messages.ntfySetupInstructions)} />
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
              <label htmlFor="topic" className="text-label">
                {intl.formatMessage(messages.topic)}
                <span className="label-required">*</span>
              </label>
              <div className="form-input-area">
                <div className="form-input-field">
                  <Field id="topic" name="topic" type="text" />
                </div>
                {errors.topic && touched.topic && (
                  <div className="error">{errors.topic as string}</div>
                )}
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="authMethodUsernamePassword" className="checkbox-label">
                {intl.formatMessage(messages.authMethodUsernamePassword)}
              </label>
              <div className="form-input-area">
                <Field
                  type="checkbox"
                  id="authMethodUsernamePassword"
                  name="authMethodUsernamePassword"
                  onChange={() => {
                    setFieldValue(
                      'authMethodUsernamePassword',
                      !values.authMethodUsernamePassword
                    );
                    if (!values.authMethodUsernamePassword) {
                      setFieldValue('authMethodToken', false);
                    }
                  }}
                />
              </div>
            </div>
            {values.authMethodUsernamePassword && (
              <>
                <div className="form-row">
                  <label htmlFor="username" className="text-label">
                    {intl.formatMessage(messages.username)}
                  </label>
                  <div className="form-input-area">
                    <div className="form-input-field">
                      <Field id="username" name="username" type="text" />
                    </div>
                  </div>
                </div>
                <div className="form-row">
                  <label htmlFor="password" className="text-label">
                    {intl.formatMessage(messages.password)}
                  </label>
                  <div className="form-input-area">
                    <div className="form-input-field">
                      <SensitiveInput as="field" id="password" name="password" />
                    </div>
                  </div>
                </div>
              </>
            )}
            <div className="form-row">
              <label htmlFor="authMethodToken" className="checkbox-label">
                {intl.formatMessage(messages.authMethodToken)}
              </label>
              <div className="form-input-area">
                <Field
                  type="checkbox"
                  id="authMethodToken"
                  name="authMethodToken"
                  onChange={() => {
                    setFieldValue('authMethodToken', !values.authMethodToken);
                    if (!values.authMethodToken) {
                      setFieldValue('authMethodUsernamePassword', false);
                    }
                  }}
                />
              </div>
            </div>
            {values.authMethodToken && (
              <div className="form-row">
                <label htmlFor="token" className="text-label">
                  {intl.formatMessage(messages.token)}
                </label>
                <div className="form-input-area">
                  <div className="form-input-field">
                    <SensitiveInput as="field" id="token" name="token" />
                  </div>
                </div>
              </div>
            )}
            <div className="form-row">
              <label htmlFor="priority" className="text-label">
                {intl.formatMessage(messages.priority)}
              </label>
              <div className="form-input-area">
                <div className="form-input-field">
                  <Field as="select" id="priority" name="priority">
                    <option value={1}>Minimum</option>
                    <option value={2}>Low</option>
                    <option value={3}>Default</option>
                    <option value={4}>High</option>
                    <option value={5}>Urgent</option>
                  </Field>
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

export default NotificationsNtfy;
