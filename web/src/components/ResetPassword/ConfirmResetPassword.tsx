import Button from '@app/components/Common/Button';
import ImageFader from '@app/components/Common/ImageFader';
import PageTitle from '@app/components/Common/PageTitle';
import SensitiveInput from '@app/components/Common/SensitiveInput';
import defineMessages from '@app/utils/defineMessages';
import { XCircleIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { Form, Formik } from 'formik';
import Link from 'next/link';
import Image from 'next/image';
import { useRouter } from 'next/router';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import * as Yup from 'yup';

const messages = defineMessages('components.ResetPassword', {
  title: 'Reset Password',
  newpassword: 'New Password',
  confirmpassword: 'Confirm Password',
  passwordrequired: 'You must provide a password of at least 8 characters',
  passwordmismatch: 'Passwords must match',
  setpassword: 'Set Password',
  backtologin: 'Back to Sign In',
  passwordset: 'Your password has been reset. You can now sign in.',
  error:
    'This password reset link is invalid or has expired. Please request a new one.',
});

interface ConfirmResetPasswordProps {
  guid: string;
}

const ConfirmResetPassword = ({ guid }: ConfirmResetPasswordProps) => {
  const intl = useIntl();
  const router = useRouter();
  const [done, setDone] = useState(false);
  const [error, setError] = useState('');

  const { data: backdrops } = useSWR<string[]>('/api/v1/backdrops', {
    refreshInterval: 0,
    refreshWhenHidden: false,
    revalidateOnFocus: false,
  });

  const Schema = Yup.object().shape({
    password: Yup.string()
      .min(8, intl.formatMessage(messages.passwordrequired))
      .required(intl.formatMessage(messages.passwordrequired)),
    confirmPassword: Yup.string()
      .oneOf(
        [Yup.ref('password')],
        intl.formatMessage(messages.passwordmismatch)
      )
      .required(intl.formatMessage(messages.passwordmismatch)),
  });

  return (
    <div className="relative flex min-h-screen flex-col bg-gray-900 py-14">
      <PageTitle title={intl.formatMessage(messages.title)} />
      <ImageFader
        backgroundImages={
          backdrops?.map(
            (backdrop) => `https://image.tmdb.org/t/p/original${backdrop}`
          ) ?? []
        }
      />
      <div className="relative z-40 mt-10 flex flex-col items-center px-4 sm:mx-auto sm:w-full sm:max-w-md">
        <div className="relative h-48 w-full max-w-full">
          <Image src="/logo_stacked.svg" alt="Logo" fill />
        </div>
      </div>
      <div className="relative z-50 mt-8 sm:mx-auto sm:w-full sm:max-w-md">
        <div
          className="bg-gray-800/50 shadow sm:rounded-lg"
          style={{ backdropFilter: 'blur(5px)' }}
        >
          {error && (
            <div className="mb-4 rounded-md bg-red-600 p-4">
              <div className="flex">
                <div className="flex-shrink-0">
                  <XCircleIcon className="h-5 w-5 text-red-300" />
                </div>
                <div className="ml-3">
                  <h3 className="text-sm font-medium text-red-300">{error}</h3>
                </div>
              </div>
            </div>
          )}
          <div className="px-10 py-8">
            <h2 className="mb-6 text-center text-lg font-bold text-neutral-200">
              {intl.formatMessage(messages.title)}
            </h2>
            {done ? (
              <p className="text-center text-sm text-gray-300">
                {intl.formatMessage(messages.passwordset)}
              </p>
            ) : (
              <Formik
                initialValues={{ password: '', confirmPassword: '' }}
                validationSchema={Schema}
                onSubmit={async (values) => {
                  setError('');
                  try {
                    await axios.post(`/api/v1/auth/reset-password/${guid}`, {
                      password: values.password,
                    });
                    setDone(true);
                    setTimeout(() => router.push('/login'), 3000);
                  } catch {
                    setError(intl.formatMessage(messages.error));
                  }
                }}
              >
                {({ errors, touched, isSubmitting, isValid }) => (
                  <Form>
                    <div className="form-row">
                      <label htmlFor="password" className="text-label">
                        {intl.formatMessage(messages.newpassword)}
                      </label>
                      <div className="form-input-area">
                        <div className="form-input-field">
                          <SensitiveInput
                            as="field"
                            id="password"
                            name="password"
                            type="text"
                          />
                        </div>
                        {errors.password && touched.password && (
                          <div className="error">{errors.password}</div>
                        )}
                      </div>
                    </div>
                    <div className="form-row">
                      <label htmlFor="confirmPassword" className="text-label">
                        {intl.formatMessage(messages.confirmpassword)}
                      </label>
                      <div className="form-input-area">
                        <div className="form-input-field">
                          <SensitiveInput
                            as="field"
                            id="confirmPassword"
                            name="confirmPassword"
                            type="text"
                          />
                        </div>
                        {errors.confirmPassword && touched.confirmPassword && (
                          <div className="error">{errors.confirmPassword}</div>
                        )}
                      </div>
                    </div>
                    <Button
                      buttonType="primary"
                      type="submit"
                      className="mt-4 w-full"
                      disabled={isSubmitting || !isValid}
                    >
                      {intl.formatMessage(messages.setpassword)}
                    </Button>
                  </Form>
                )}
              </Formik>
            )}
            <div className="mt-6 text-center text-sm">
              <Link
                href="/login"
                className="text-indigo-500 hover:text-indigo-400"
              >
                {intl.formatMessage(messages.backtologin)}
              </Link>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};

export default ConfirmResetPassword;
