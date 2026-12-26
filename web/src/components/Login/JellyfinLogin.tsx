// The Jellyfin equivalent of LocalLogin.tsx, shown in the same primary-slot
// position once the media server is configured for Jellyfin (#296). Unlike
// Plex's PlexLoginButton (which opens an OAuth popup), Jellyfin signs in
// with a plain username/password form straight to POST /api/v1/auth/jellyfin
// -- no server URL field here, since that's already saved from Setup.
import Button from '@app/components/Common/Button';
import SensitiveInput from '@app/components/Common/SensitiveInput';
import useSettings from '@app/hooks/useSettings';
import defineMessages from '@app/utils/defineMessages';
import { ArrowLeftOnRectangleIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import * as Yup from 'yup';

const messages = defineMessages('components.Login', {
  loginwithjellyfin: 'Login with {mediaServerName}',
  username: 'Username',
  password: 'Password',
  email: 'Email Address',
  jellyfinEmailTip:
    'Jellyfin accounts have no email address of their own; {applicationTitle} uses this one for notifications.',
  validationusernamerequired: 'You must provide a username',
  validationpasswordrequired: 'You must provide a password',
  validationemailrequired: 'You must provide a valid email address',
  loginerror: 'Something went wrong while trying to sign in.',
  credentialerror: 'The username, password or server details are incorrect.',
  signingin: 'Signing In\u2026',
  signin: 'Sign In',
});

interface JellyfinLoginProps {
  revalidate: () => void;
}

const JellyfinLogin = ({ revalidate }: JellyfinLoginProps) => {
  const intl = useIntl();
  const settings = useSettings();
  const [loginError, setLoginError] = useState<string | null>(null);

  const LoginSchema = Yup.object().shape({
    username: Yup.string().required(
      intl.formatMessage(messages.validationusernamerequired)
    ),
    password: Yup.string().required(
      intl.formatMessage(messages.validationpasswordrequired)
    ),
    email: Yup.string()
      .email()
      .required(intl.formatMessage(messages.validationemailrequired)),
  });

  return (
    <Formik
      initialValues={{ username: '', password: '', email: '' }}
      validationSchema={LoginSchema}
      validateOnBlur={false}
      onSubmit={async (values) => {
        try {
          await axios.post('/api/v1/auth/jellyfin', values);
        } catch (e) {
          setLoginError(
            intl.formatMessage(
              axios.isAxiosError(e) && e.response?.status === 403
                ? messages.credentialerror
                : messages.loginerror
            )
          );
        } finally {
          revalidate();
        }
      }}
    >
      {({ errors, touched, isSubmitting, isValid }) => (
        <Form data-form-type="login">
          <div>
            <h2 className="-mt-1 mb-6 text-center text-lg font-bold text-neutral-200">
              {intl.formatMessage(messages.loginwithjellyfin, {
                mediaServerName: 'Jellyfin',
              })}
            </h2>

            <div className="mb-4 mt-1">
              <div className="form-input-field">
                <Field
                  id="username"
                  name="username"
                  placeholder={intl.formatMessage(messages.username)}
                  type="text"
                  data-testid="username"
                  className="!bg-gray-700/80 placeholder:text-gray-400"
                />
              </div>
              {errors.username && touched.username && (
                <div className="error">{errors.username}</div>
              )}
            </div>
            <div className="mb-4 mt-1">
              <div className="form-input-field">
                <SensitiveInput
                  as="field"
                  id="password"
                  name="password"
                  type="password"
                  placeholder={intl.formatMessage(messages.password)}
                  autoComplete="current-password"
                  data-testid="password"
                  className="!bg-gray-700/80 placeholder:text-gray-400"
                />
              </div>
              {errors.password && touched.password && (
                <div className="error">{errors.password}</div>
              )}
            </div>
            <div className="mb-2 mt-1">
              <div className="form-input-field">
                <Field
                  id="email"
                  name="email"
                  placeholder={intl.formatMessage(messages.email)}
                  type="text"
                  inputMode="email"
                  data-testid="email"
                  className="!bg-gray-700/80 placeholder:text-gray-400"
                />
              </div>
              <div className="mt-1 text-xs text-gray-400">
                {intl.formatMessage(messages.jellyfinEmailTip, {
                  applicationTitle: settings.currentSettings.applicationTitle,
                })}
              </div>
              {errors.email && touched.email && (
                <div className="error">{errors.email}</div>
              )}
            </div>
            {loginError && (
              <div className="mb-2 mt-1 sm:col-span-2 sm:mt-0">
                <div className="error">{loginError}</div>
              </div>
            )}
          </div>

          <Button
            buttonType="primary"
            type="submit"
            disabled={isSubmitting || !isValid}
            data-testid="jellyfin-signin-button"
            className="mt-2 w-full shadow-sm"
          >
            <ArrowLeftOnRectangleIcon />
            <span>
              {isSubmitting
                ? intl.formatMessage(messages.signingin)
                : intl.formatMessage(messages.signin)}
            </span>
          </Button>
        </Form>
      )}
    </Formik>
  );
};

export default JellyfinLogin;
