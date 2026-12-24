import Alert from '@app/components/Common/Alert';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import NotificationTypeSelector from '@app/components/NotificationTypeSelector';
import SettingsBadge from '@app/components/Settings/SettingsBadge';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { isValidURL } from '@app/utils/urlValidationHelper';
import {
  ArrowDownOnSquareIcon,
  BeakerIcon,
  PlusIcon,
  TrashIcon,
} from '@heroicons/react/24/outline';
import { ArrowPathIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import * as Yup from 'yup';

// Trimmed from upstream's default webhook payload template: no Issues,
// comments, imdb/tvdb ids or Jellyfin media ids, since this rewrite has
// none of that data to fill them with (see Payload in
// internal/notifications/notifications.go, and sendWebhook's keymap).
const defaultPayload = {
  notification_type: '{{notification_type}}',
  event: '{{event}}',
  subject: '{{subject}}',
  message: '{{message}}',
  image: '{{image}}',
  '{{media}}': {
    media_type: '{{media_type}}',
    tmdbId: '{{media_tmdbid}}',
  },
  '{{request}}': {
    request_id: '{{request_id}}',
    requestedBy_username: '{{requestedBy_username}}',
    requestedBy_email: '{{requestedBy_email}}',
  },
  '{{extra}}': [],
};

const availableVariables = [
  'notification_type',
  'event',
  'subject',
  'message',
  'image',
  'media_type',
  'media_tmdbid',
  'request_id',
  'requestedBy_username',
  'requestedBy_email',
  'notifyuser_username',
  'notifyuser_email',
]
  .map((v) => `{{${v}}}`)
  .join(', ');

const messages = defineMessages(
  'components.Settings.Notifications.NotificationsWebhook',
  {
    agentenabled: 'Enable Agent',
    webhookUrl: 'Webhook URL',
    supportVariables: 'Support URL Variables',
    authheader: 'Authorization Header',
    customHeaders: 'Custom Headers',
    customHeadersTip: 'Add custom HTTP headers to include with webhook requests',
    customHeadersAdd: 'Add Header',
    customHeadersRemove: 'Remove',
    customHeadersKey: 'Header Name',
    customHeadersValue: 'Header Value',
    customHeadersIncomplete: 'All headers must have both name and value',
    customHeadersAuthConflict:
      'Cannot use both Authorization Header and custom Authorization header. Please remove one.',
    validationJsonPayloadRequired: 'You must provide a valid JSON payload',
    webhooksettingssaved: 'Webhook notification settings saved successfully!',
    webhooksettingsfailed: 'Webhook notification settings failed to save.',
    toastWebhookTestSending: 'Sending webhook test notification…',
    toastWebhookTestSuccess: 'Webhook test notification sent!',
    toastWebhookTestFailed: 'Webhook test notification failed to send.',
    resetPayload: 'Reset to Default',
    resetPayloadSuccess: 'JSON payload reset successfully!',
    customJson: 'JSON Payload',
    validationWebhookUrl: 'You must provide a valid URL',
    validationTypes: 'You must select at least one notification type',
    setupInstructions:
      'Point this at any endpoint that accepts an HTTP POST with a JSON body \u2014 your own server, an automation tool like n8n, or a service\u2019s webhook trigger. Customize the JSON Payload below using the listed {{variables}}.',
  }
);

const NotificationsWebhook = () => {
  const intl = useIntl();
  const { addToast, removeToast } = useToasts();
  const [isTesting, setIsTesting] = useState(false);
  const {
    data,
    error,
    mutate: revalidate,
  } = useSWR('/api/v1/settings/notifications/webhook');

  const Schema = Yup.object().shape({
    webhookUrl: Yup.string()
      .when('enabled', {
        is: true,
        then: (schema) =>
          schema.nullable().required(intl.formatMessage(messages.validationWebhookUrl)),
        otherwise: (schema) => schema.nullable(),
      })
      .test(
        'valid-url',
        intl.formatMessage(messages.validationWebhookUrl),
        function (value) {
          const { supportVariables } = this.parent;
          return supportVariables || isValidURL(value);
        }
      ),
    customHeaders: Yup.array()
      .of(
        Yup.object().shape({
          key: Yup.string(),
          value: Yup.string(),
        })
      )
      .test(
        'complete-headers',
        intl.formatMessage(messages.customHeadersIncomplete),
        function (headers) {
          if (!headers || headers.length === 0) return true;
          return headers.every(
            (header) =>
              (!header.key || !header.key.trim()) === (!header.value || !header.value.trim())
          );
        }
      )
      .test(
        'auth-conflict',
        intl.formatMessage(messages.customHeadersAuthConflict),
        function (headers) {
          const { authHeader } = this.parent;
          if (!authHeader || !headers || headers.length === 0) return true;
          return !headers.some(
            (header) =>
              header.key && header.value && header.key.trim().toLowerCase() === 'authorization'
          );
        }
      ),
    jsonPayload: Yup.string()
      .when('enabled', {
        is: true,
        then: (schema) =>
          schema.nullable().required(intl.formatMessage(messages.validationJsonPayloadRequired)),
        otherwise: (schema) => schema.nullable(),
      })
      .test(
        'validate-json',
        intl.formatMessage(messages.validationJsonPayloadRequired),
        (value) => {
          try {
            JSON.parse(value ?? '');
            return true;
          } catch {
            return false;
          }
        }
      ),
  });

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  const buildSubmitValues = (values: {
    enabled: boolean;
    types: number;
    webhookUrl: string;
    jsonPayload: string;
    authHeader: string;
    customHeaders: { key: string; value: string }[];
    supportVariables: boolean;
  }) => ({
    enabled: values.enabled,
    types: values.types,
    webhookUrl: values.webhookUrl,
    jsonPayload: values.jsonPayload,
    authHeader: values.authHeader,
    customHeaders: (values.customHeaders ?? [])
      .map((h) => ({ key: h.key?.trim() ?? '', value: h.value?.trim() ?? '' }))
      .filter((h) => h.key.length > 0 && h.value.length > 0),
    supportVariables: values.supportVariables,
  });

  return (
    <Formik
      initialValues={{
        enabled: data.enabled,
        types: data.types,
        webhookUrl: data.webhookUrl,
        jsonPayload: data.jsonPayload || JSON.stringify(defaultPayload, undefined, '    '),
        authHeader: data.authHeader,
        customHeaders: data.customHeaders ?? [],
        supportVariables: data.supportVariables ?? false,
      }}
      validationSchema={Schema}
      onSubmit={async (values) => {
        try {
          await axios.post('/api/v1/settings/notifications/webhook', buildSubmitValues(values));
          addToast(intl.formatMessage(messages.webhooksettingssaved), {
            appearance: 'success',
            autoDismiss: true,
          });
        } catch {
          addToast(intl.formatMessage(messages.webhooksettingsfailed), {
            appearance: 'error',
            autoDismiss: true,
          });
        } finally {
          revalidate();
        }
      }}
    >
      {({ errors, touched, isSubmitting, values, isValid, setFieldValue, setFieldTouched }) => {
        const resetPayload = () => {
          setFieldValue('jsonPayload', JSON.stringify(defaultPayload, undefined, '    '));
          addToast(intl.formatMessage(messages.resetPayloadSuccess), {
            appearance: 'info',
            autoDismiss: true,
          });
        };

        const testSettings = async () => {
          setIsTesting(true);
          let toastId: string | undefined;
          try {
            addToast(
              intl.formatMessage(messages.toastWebhookTestSending),
              { autoDismiss: false, appearance: 'info' },
              (id) => {
                toastId = id;
              }
            );
            await axios.post(
              '/api/v1/settings/notifications/webhook/test',
              buildSubmitValues(values)
            );
            if (toastId) removeToast(toastId);
            addToast(intl.formatMessage(messages.toastWebhookTestSuccess), {
              autoDismiss: true,
              appearance: 'success',
            });
          } catch {
            if (toastId) removeToast(toastId);
            addToast(intl.formatMessage(messages.toastWebhookTestFailed), {
              autoDismiss: true,
              appearance: 'error',
            });
          } finally {
            setIsTesting(false);
          }
        };

        return (
          <Form className="section">
            <Alert type="info" title={intl.formatMessage(messages.setupInstructions)} />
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
              <label htmlFor="supportVariables" className="checkbox-label">
                <span className="mr-2">{intl.formatMessage(messages.supportVariables)}</span>
                <SettingsBadge badgeType="experimental" />
                <span className="label-tip">{availableVariables}</span>
              </label>
              <div className="form-input-area">
                <Field type="checkbox" id="supportVariables" name="supportVariables" />
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="webhookUrl" className="text-label">
                {intl.formatMessage(messages.webhookUrl)}
                <span className="label-required">*</span>
              </label>
              <div className="form-input-area">
                <div className="form-input-field">
                  <Field id="webhookUrl" name="webhookUrl" type="text" inputMode="url" />
                </div>
                {errors.webhookUrl && touched.webhookUrl && (
                  <div className="error">{errors.webhookUrl as string}</div>
                )}
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="authHeader" className="text-label">
                {intl.formatMessage(messages.authheader)}
              </label>
              <div className="form-input-area">
                <div className="form-input-field">
                  <Field id="authHeader" name="authHeader" type="text" />
                </div>
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="customHeaders" className="text-label">
                {intl.formatMessage(messages.customHeaders)}
                <span className="label-tip">{intl.formatMessage(messages.customHeadersTip)}</span>
              </label>
              <div className="form-input-area">
                <div className="space-y-2">
                  {values.customHeaders.map(
                    (header: { key: string; value: string }, index: number) => (
                      <div key={index} className="flex gap-2">
                        <div className="flex-1">
                          <div className="form-input-field">
                            <Field
                              name={`customHeaders.${index}.key`}
                              type="text"
                              placeholder={intl.formatMessage(messages.customHeadersKey)}
                            />
                          </div>
                        </div>
                        <div className="flex-1">
                          <div className="form-input-field">
                            <Field
                              name={`customHeaders.${index}.value`}
                              type="text"
                              placeholder={intl.formatMessage(messages.customHeadersValue)}
                            />
                          </div>
                        </div>
                        <div className="flex items-center">
                          <Button
                            buttonType="danger"
                            buttonSize="sm"
                            onClick={(e) => {
                              e.preventDefault();
                              setFieldValue(
                                'customHeaders',
                                values.customHeaders.filter(
                                  (_: { key: string; value: string }, i: number) => i !== index
                                )
                              );
                            }}
                            title={intl.formatMessage(messages.customHeadersRemove)}
                          >
                            <TrashIcon />
                          </Button>
                        </div>
                      </div>
                    )
                  )}
                  <Button
                    buttonType="default"
                    buttonSize="sm"
                    onClick={(e) => {
                      e.preventDefault();
                      setFieldValue('customHeaders', [
                        ...values.customHeaders,
                        { key: '', value: '' },
                      ]);
                    }}
                  >
                    <PlusIcon />
                    <span>{intl.formatMessage(messages.customHeadersAdd)}</span>
                  </Button>
                </div>
                {errors.customHeaders && touched.customHeaders && (
                  <div className="error">{errors.customHeaders as string}</div>
                )}
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="jsonPayload" className="text-label">
                {intl.formatMessage(messages.customJson)}
                <span className="label-required">*</span>
              </label>
              <div className="form-input-area">
                <div className="form-input-field">
                  <Field
                    as="textarea"
                    id="jsonPayload"
                    name="jsonPayload"
                    rows={16}
                    className="font-mono text-xs"
                  />
                </div>
                {errors.jsonPayload && touched.jsonPayload && (
                  <div className="error">{errors.jsonPayload as string}</div>
                )}
                <div className="mt-2">
                  <Button
                    buttonSize="sm"
                    onClick={(e) => {
                      e.preventDefault();
                      resetPayload();
                    }}
                  >
                    <ArrowPathIcon />
                    <span>{intl.formatMessage(messages.resetPayload)}</span>
                  </Button>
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

export default NotificationsWebhook;
