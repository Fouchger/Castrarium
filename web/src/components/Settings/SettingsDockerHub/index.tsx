import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownOnSquareIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Settings.SettingsDockerHub', {
  dockerhub: 'Docker Hub',
  dockerhubSettings: 'Docker Hub Login',
  dockerhubSettingsDescription:
    'Optional: logging in raises image pulls (for Gluetun and qBittorrent) above the stricter rate limit anonymous pulls get, which can otherwise be hit as a transient "retry-after" error. Without this, Castrarium automatically retries a throttled pull a few times instead.',
  username: 'Username',
  password: 'Password or Access Token',
  saveSuccess: 'Docker Hub settings saved',
  saveFailure: 'Failed to save Docker Hub settings',
  loginSucceeded: 'Logged in to Docker Hub',
  loginFailed: 'Settings saved, but Docker Hub login failed: {error}',
});

interface DockerHubSettings {
  username: string;
  password: string;
}

interface SaveResponse {
  loginSucceeded?: boolean;
  loginError?: string;
}

const SettingsDockerHub = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data, mutate } = useSWR<DockerHubSettings>('/api/v1/settings/dockerhub');

  if (!data) {
    return <LoadingSpinner />;
  }

  return (
    <>
      <PageTitle title={intl.formatMessage(messages.dockerhub)} />
      <div className="mb-6">
        <h3 className="heading">{intl.formatMessage(messages.dockerhubSettings)}</h3>
        <p className="description">
          {intl.formatMessage(messages.dockerhubSettingsDescription)}
        </p>
      </div>

      <div className="section">
        <Formik
          initialValues={data}
          onSubmit={async (values) => {
            try {
              const response = await axios.post<SaveResponse>(
                '/api/v1/settings/dockerhub',
                values
              );
              await mutate(values, false);
              addToast(intl.formatMessage(messages.saveSuccess), {
                appearance: 'success',
                autoDismiss: true,
              });
              if (response.data.loginSucceeded) {
                addToast(intl.formatMessage(messages.loginSucceeded), {
                  appearance: 'success',
                  autoDismiss: true,
                });
              } else if (response.data.loginError) {
                addToast(
                  intl.formatMessage(messages.loginFailed, {
                    error: response.data.loginError,
                  }),
                  { appearance: 'error', autoDismiss: true }
                );
              }
            } catch {
              addToast(intl.formatMessage(messages.saveFailure), {
                appearance: 'error',
                autoDismiss: true,
              });
            }
          }}
        >
          {({ isSubmitting }) => (
            <Form className="section">
              <div className="form-row">
                <label htmlFor="username" className="text-label">
                  {intl.formatMessage(messages.username)}
                </label>
                <div className="form-input-area">
                  <Field type="text" id="username" name="username" autoComplete="off" />
                </div>
              </div>

              <div className="form-row">
                <label htmlFor="password" className="text-label">
                  {intl.formatMessage(messages.password)}
                </label>
                <div className="form-input-area">
                  <Field
                    type="password"
                    id="password"
                    name="password"
                    autoComplete="new-password"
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

export default SettingsDockerHub;
