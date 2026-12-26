import { Transition } from '@headlessui/react';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Modal from '@app/components/Common/Modal';
import PageTitle from '@app/components/Common/PageTitle';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownOnSquareIcon, ArrowRightOnRectangleIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { Fragment, useEffect, useRef, useState } from 'react';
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
  signin: 'Sign In with Docker Hub',
  signintitle: 'Sign In with Docker Hub',
  signinstarting: 'Starting sign-in…',
  signincode: 'Your one-time code is:',
  signininstructions: 'Open the link below and enter this code to finish signing in.',
  signinopenlink: 'Open login.docker.com/activate',
  signinwaiting: 'Waiting for you to finish signing in…',
  signinsucceeded: 'Signed in to Docker Hub as {username}',
  signinfailed: 'Sign-in failed: {error}',
  signinretry: 'Try Again',
  signinstartfailed: 'Could not start Docker Hub sign-in: {error}',
});

interface DockerHubSettings {
  username: string;
  password: string;
}

interface SaveResponse {
  loginSucceeded?: boolean;
  loginError?: string;
}

type DeviceLoginStatus = 'pending' | 'succeeded' | 'failed';

interface DeviceLoginState {
  status: DeviceLoginStatus;
  userCode?: string;
  verificationUrl?: string;
  username?: string;
  error?: string;
}

// Polls the device-code sign-in Settings just started (see issue #114 and
// internal/dockerctl.StartDeviceLogin) until it reaches a terminal state,
// or the modal using this hook is closed.
const useDeviceLoginPolling = (active: boolean, onSettled: () => void) => {
  const [state, setState] = useState<DeviceLoginState | null>(null);
  const onSettledRef = useRef(onSettled);
  onSettledRef.current = onSettled;

  useEffect(() => {
    if (!active) {
      setState(null);
      return;
    }

    let cancelled = false;
    const poll = async () => {
      try {
        const response = await axios.get<DeviceLoginState>(
          '/api/v1/settings/dockerhub/device-login'
        );
        if (cancelled) {
          return;
        }
        setState(response.data);
        if (response.data.status !== 'pending') {
          onSettledRef.current();
          return;
        }
        setTimeout(poll, 1500);
      } catch {
        if (!cancelled) {
          setTimeout(poll, 1500);
        }
      }
    };
    poll();

    return () => {
      cancelled = true;
    };
  }, [active]);

  return state;
};

const SettingsDockerHub = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data, mutate } = useSWR<DockerHubSettings>('/api/v1/settings/dockerhub');

  const [showSignIn, setShowSignIn] = useState(false);
  const [polling, setPolling] = useState(false);
  const [startError, setStartError] = useState<string | null>(null);

  const deviceLogin = useDeviceLoginPolling(polling, () => setPolling(false));

  useEffect(() => {
    if (deviceLogin?.status === 'succeeded') {
      addToast(
        intl.formatMessage(messages.signinsucceeded, { username: deviceLogin.username }),
        { appearance: 'success', autoDismiss: true }
      );
      mutate();
      setShowSignIn(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [deviceLogin?.status]);

  const startSignIn = async () => {
    setStartError(null);
    setShowSignIn(true);
    try {
      await axios.post('/api/v1/settings/dockerhub/device-login');
      setPolling(true);
    } catch (e) {
      const message = axios.isAxiosError(e)
        ? e.response?.data?.message ?? e.message
        : 'unknown error';
      setStartError(message);
    }
  };

  const closeSignIn = async () => {
    if (polling) {
      setPolling(false);
      try {
        await axios.delete('/api/v1/settings/dockerhub/device-login');
      } catch {
        // Best effort -- the background attempt will still time out on its
        // own (see dockerctl.deviceLoginTimeout) even if this didn't land.
      }
    }
    setShowSignIn(false);
  };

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

      <div className="section mb-6">
        <Button buttonType="primary" onClick={startSignIn}>
          <ArrowRightOnRectangleIcon />
          <span>{intl.formatMessage(messages.signin)}</span>
        </Button>
      </div>

      {showSignIn && (
        <Transition
          as={Fragment}
          show
          appear
          enter="transition-opacity duration-300"
          enterFrom="opacity-0"
          enterTo="opacity-100"
        >
          <Modal
            title={intl.formatMessage(messages.signintitle)}
            onCancel={closeSignIn}
            cancelText={intl.formatMessage(globalMessages.close)}
            backgroundClickable
          >
            <div className="space-y-4 text-center">
              {startError && (
                <>
                  <p className="text-red-400">
                    {intl.formatMessage(messages.signinstartfailed, { error: startError })}
                  </p>
                  <Button buttonType="primary" onClick={startSignIn}>
                    {intl.formatMessage(messages.signinretry)}
                  </Button>
                </>
              )}
  
              {!startError && (!deviceLogin || !deviceLogin.userCode) && !deviceLogin?.error && (
                <>
                  <LoadingSpinner />
                  <p>{intl.formatMessage(messages.signinstarting)}</p>
                </>
              )}
  
              {!startError && deviceLogin?.userCode && deviceLogin.status === 'pending' && (
                <>
                  <p>{intl.formatMessage(messages.signincode)}</p>
                  <p className="text-2xl font-bold tracking-widest">{deviceLogin.userCode}</p>
                  <p className="description">{intl.formatMessage(messages.signininstructions)}</p>
                  {deviceLogin.verificationUrl && (
                    <a
                      href={deviceLogin.verificationUrl}
                      target="_blank"
                      rel="noreferrer"
                      className="text-indigo-400 underline"
                    >
                      {intl.formatMessage(messages.signinopenlink)}
                    </a>
                  )}
                  <div className="flex items-center justify-center space-x-2">
                    <LoadingSpinner />
                    <p>{intl.formatMessage(messages.signinwaiting)}</p>
                  </div>
                </>
              )}
  
              {!startError && deviceLogin?.status === 'failed' && (
                <>
                  <p className="text-red-400">
                    {intl.formatMessage(messages.signinfailed, {
                      error: deviceLogin.error ?? 'unknown error',
                    })}
                  </p>
                  <Button buttonType="primary" onClick={startSignIn}>
                    {intl.formatMessage(messages.signinretry)}
                  </Button>
                </>
              )}
            </div>
          </Modal>
        </Transition>
      )}

      <div className="section">
        <Formik
          initialValues={data}
          enableReinitialize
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
