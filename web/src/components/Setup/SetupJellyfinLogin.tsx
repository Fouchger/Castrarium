import Button from '@app/components/Common/Button';
import { useUser } from '@app/hooks/useUser';
import defineMessages from '@app/utils/defineMessages';
import axios from 'axios';
import { Field, Formik } from 'formik';
import { useEffect, useState } from 'react';
import { FormattedMessage, useIntl } from 'react-intl';
import * as Yup from 'yup';

// Jellyfin has no OAuth popup like Plex's (web/src/components/Setup/
// SetupLogin.tsx): the server URL, admin username/password and a notify
// email all go in one form, straight to POST /api/v1/auth/jellyfin (#296).
const messages = defineMessages('components.Setup', {
  signin: 'Sign in to your account',
  signinWithJellyfin: 'Enter your Jellyfin server details',
  serverUrl: 'Server URL',
  username: 'Username',
  password: 'Password',
  email: 'Email Address',
  emailTip:
    'Jellyfin accounts have no email address of their own; Castrarium uses this one for notifications.',
  signingin: 'Signing in\u2026',
  signinbutton: 'Sign In',
  loginerror: 'Something went wrong while signing in.',
  validationServerUrlRequired: 'You must provide a valid server URL',
  validationUsernameRequired: 'You must provide a username',
  validationPasswordRequired: 'You must provide a password',
  validationEmailRequired: 'You must provide a valid email address',
  back: 'Go back',
});

interface SetupJellyfinLoginProps {
  onCancel: () => void;
  onComplete: () => void;
}

const SetupJellyfinLogin = ({ onCancel, onComplete }: SetupJellyfinLoginProps) => {
  const intl = useIntl();
  const [loginError, setLoginError] = useState<string | null>(null);
  const { user, revalidate } = useUser();

  const JellyfinLoginSchema = Yup.object().shape({
    serverUrl: Yup.string().required(
      intl.formatMessage(messages.validationServerUrlRequired)
    ),
    username: Yup.string().required(
      intl.formatMessage(messages.validationUsernameRequired)
    ),
    password: Yup.string().required(
      intl.formatMessage(messages.validationPasswordRequired)
    ),
    email: Yup.string()
      .email()
      .required(intl.formatMessage(messages.validationEmailRequired)),
  });

  useEffect(() => {
    if (user) {
      onComplete();
    }
  }, [user, onComplete]);

  return (
    <div className="p-4">
      <div className="mb-2 flex justify-center text-xl font-bold">
        <FormattedMessage {...messages.signin} />
      </div>
      <div className="mb-2 flex justify-center pb-6 text-sm">
        <FormattedMessage {...messages.signinWithJellyfin} />
      </div>
      <Formik
        initialValues={{ serverUrl: '', username: '', password: '', email: '' }}
        validationSchema={JellyfinLoginSchema}
        onSubmit={async (values) => {
          setLoginError(null);
          try {
            const response = await axios.post('/api/v1/auth/jellyfin', values);
            if (response.data?.id) {
              revalidate();
            }
          } catch {
            setLoginError(intl.formatMessage(messages.loginerror));
          }
        }}
      >
        {({ errors, touched, handleSubmit, isSubmitting }) => (
          <form className="section" onSubmit={handleSubmit}>
            <div className="form-row">
              <label htmlFor="serverUrl" className="text-label">
                {intl.formatMessage(messages.serverUrl)}
                <span className="label-required">*</span>
              </label>
              <div className="form-input-area">
                <Field
                  type="text"
                  inputMode="url"
                  id="serverUrl"
                  name="serverUrl"
                  placeholder="http://jellyfin.example.com:8096"
                />
                {errors.serverUrl && touched.serverUrl && (
                  <div className="error">{errors.serverUrl}</div>
                )}
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="username" className="text-label">
                {intl.formatMessage(messages.username)}
                <span className="label-required">*</span>
              </label>
              <div className="form-input-area">
                <Field type="text" id="username" name="username" />
                {errors.username && touched.username && (
                  <div className="error">{errors.username}</div>
                )}
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="password" className="text-label">
                {intl.formatMessage(messages.password)}
                <span className="label-required">*</span>
              </label>
              <div className="form-input-area">
                <Field type="password" id="password" name="password" />
                {errors.password && touched.password && (
                  <div className="error">{errors.password}</div>
                )}
              </div>
            </div>
            <div className="form-row">
              <label htmlFor="email" className="text-label">
                {intl.formatMessage(messages.email)}
                <span className="label-required">*</span>
                <span className="label-tip">
                  {intl.formatMessage(messages.emailTip)}
                </span>
              </label>
              <div className="form-input-area">
                <Field type="text" inputMode="email" id="email" name="email" />
                {errors.email && touched.email && (
                  <div className="error">{errors.email}</div>
                )}
              </div>
            </div>
            {loginError && <div className="error mb-2">{loginError}</div>}
            <div className="mt-4 flex justify-between">
              <Button buttonType="default" type="button" onClick={() => onCancel()}>
                <FormattedMessage {...messages.back} />
              </Button>
              <Button buttonType="primary" type="submit" disabled={isSubmitting}>
                {isSubmitting
                  ? intl.formatMessage(messages.signingin)
                  : intl.formatMessage(messages.signinbutton)}
              </Button>
            </div>
          </form>
        )}
      </Formik>
    </div>
  );
};

export default SetupJellyfinLogin;
